package data

import (
	"context"
	"encoding/base64"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"orafo/internal/domain"
)

func projectListFixture(t *testing.T) (*Store, Principal) {
	t.Helper()
	s := testStore(t)
	ss, e := s.Setup(context.Background(), "project-list-owner", "project-list-test-password")
	if e != nil {
		t.Fatal(e)
	}
	return s, ss.Principal
}
func projectListSeed(t *testing.T, s *Store, p Principal, n int) {
	t.Helper()
	_, e := s.Pool.Exec(context.Background(), `INSERT INTO projects(id,workspace_id,branch_id,board_id,timeline_id,name,kind,status,created_at,updated_at) SELECT md5($1::text||':p:'||i)::uuid,$1::uuid,md5($1::text||':b:'||i)::uuid,md5($1::text||':o:'||i)::uuid,md5($1::text||':t:'||i)::uuid,'同名项目',CASE WHEN i%2=0 THEN 'visual' ELSE 'blank' END,CASE WHEN i<=20 THEN 'active' ELSE 'archived' END,'2026-01-01'::timestamptz,'2026-01-01'::timestamptz FROM generate_series(1,$2::int) i`, p.WorkspaceID, n)
	if e != nil {
		t.Fatal(e)
	}
}
func projectPage(t *testing.T, s *Store, p Principal, q domain.ProjectListQuery, cursor string) domain.ProjectPage {
	t.Helper()
	page, e := s.ListProjectsPage(context.Background(), p, q, cursor)
	if e != nil {
		t.Fatal(e)
	}
	if page.Scope.WorkspaceID != p.WorkspaceID || page.Scope.UserID != p.UserID {
		t.Fatal("page authority omitted or changed", page.Scope)
	}
	return page
}
func TestProjectListBoundaryPagesStableTiesAndNoWrites(t *testing.T) {
	s, p := projectListFixture(t)
	for _, n := range []int{0, 1, 50, 51, 100, 101, 310} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			if _, e := s.Pool.Exec(context.Background(), `DELETE FROM projects WHERE workspace_id=$1`, p.WorkspaceID); e != nil {
				t.Fatal(e)
			}
			projectListSeed(t, s, p, n)
			for _, order := range []string{"updated", "name"} {
				cursor, digest := "", ""
				ids := []string{}
				rounds := 0
				for {
					v := projectPage(t, s, p, domain.ProjectListQuery{Sort: order, Limit: 50}, cursor)
					if v.MatchedCount != int64(n) || len(v.Projects) > 50 || v.CheckedAt == "" {
						t.Fatal(v)
					}
					if digest != "" && v.CatalogDigest != digest {
						t.Fatal("mixed digest")
					}
					digest = v.CatalogDigest
					for _, a := range v.Projects {
						ids = append(ids, a.ID)
					}
					rounds++
					if !v.HasMore {
						if v.NextCursor != nil {
							t.Fatal("terminal cursor")
						}
						break
					}
					if v.NextCursor == nil || rounds > 10 {
						t.Fatal("missing or cyclic cursor")
					}
					cursor = *v.NextCursor
				}
				if len(ids) != n {
					t.Fatal("missing projects", len(ids), n)
				}
				want := append([]string{}, ids...)
				sort.Strings(want)
				if order == "updated" {
					sort.Sort(sort.Reverse(sort.StringSlice(want)))
				}
				for i := range ids {
					if ids[i] != want[i] || (i > 0 && ids[i] == ids[i-1]) {
						t.Fatal("unstable ID tie break", order, ids)
					}
				}
			}
			var writes int
			if e := s.Pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM commands)+(SELECT count(*) FROM domain_events)+(SELECT count(*) FROM runtime_runs)`).Scan(&writes); e != nil || writes != 0 {
				t.Fatal("directory created business work", writes, e)
			}
		})
	}
}
func TestProjectListFiltersBeforeLimitAndLiteralSearch(t *testing.T) {
	s, p := projectListFixture(t)
	projectListSeed(t, s, p, 310)
	ctx := context.Background()
	if _, e := s.Pool.Exec(ctx, `UPDATE projects SET updated_at=CASE WHEN status='archived' THEN '2026-03-01'::timestamptz ELSE '2026-01-01'::timestamptz END WHERE workspace_id=$1`, p.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	legacy, e := s.ListProjects(ctx, p)
	if e != nil || len(legacy) != 100 {
		t.Fatal(e)
	}
	for _, v := range legacy {
		if v.Status != "archived" {
			t.Fatal("fixture did not reproduce legacy cap")
		}
	}
	active := projectPage(t, s, p, domain.ProjectListQuery{Status: "active", Limit: 3}, "")
	if len(active.Projects) != 3 || active.MatchedCount != 20 || !active.HasMore {
		t.Fatal(active)
	}
	visual := projectPage(t, s, p, domain.ProjectListQuery{Status: "active", Kind: "visual", Limit: 100}, "")
	if len(visual.Projects) != 10 || visual.HasMore {
		t.Fatal(visual)
	}
	name := "Only 100%_\\中文🔎"
	id := active.Projects[0].ID
	if _, e = s.Pool.Exec(ctx, `UPDATE projects SET name=$2 WHERE id=$1`, id, name); e != nil {
		t.Fatal(e)
	}
	for _, q := range []string{"  100%_\\中文🔎  ", "only 100%"} {
		v := projectPage(t, s, p, domain.ProjectListQuery{Q: q, Limit: 1}, "")
		if len(v.Projects) != 1 || v.Projects[0].ID != id || v.MatchedCount != 1 {
			t.Fatal("literal name filter", q, v)
		}
	}
	if v := projectPage(t, s, p, domain.ProjectListQuery{Q: "not present", Limit: 1}, ""); v.MatchedCount != 0 || len(v.Projects) != 0 || v.NextCursor != nil {
		t.Fatal(v)
	}
}
func TestProjectListCursorScopeQueryExpiryAndStrictEncoding(t *testing.T) {
	s, p := projectListFixture(t)
	projectListSeed(t, s, p, 3)
	q := domain.ProjectListQuery{Limit: 1}
	first := projectPage(t, s, p, q, "")
	raw := *first.NextCursor
	cur, e := projectListDecode(raw)
	if e != nil {
		t.Fatal(e)
	}
	for name, change := range map[string]func(*projectListCursor){"actor": func(c *projectListCursor) { c.Actor = domain.ID() }, "workspace": func(c *projectListCursor) { c.Workspace = domain.ID() }, "limit": func(c *projectListCursor) { c.Query.Limit = 2 }, "query": func(c *projectListCursor) { c.Query.Q = "changed" }, "sort": func(c *projectListCursor) { c.Query.Sort = "name" }, "scope": func(c *projectListCursor) { c.TokenScope = "read" }, "last-key": func(c *projectListCursor) { c.LastName = "not the true last name" }, "expired": func(c *projectListCursor) {
		c.IssuedAt = time.Now().Add(-16 * time.Minute).UTC().Format(time.RFC3339Nano)
		c.ExpiresAt = time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano)
	}} {
		t.Run(name, func(t *testing.T) {
			c := cur
			change(&c)
			if v, e := s.ListProjectsPage(context.Background(), p, q, projectListEncode(c)); errorCode(e) != "invalid_argument" || v.Projects != nil {
				t.Fatal(v, e)
			}
		})
	}
	decoded, _ := base64.RawURLEncoding.DecodeString(raw)
	for _, bad := range []string{"x", raw + "=", raw + "\n", strings.Repeat("a", 8193), base64.RawURLEncoding.EncodeToString(append(decoded, ' ')), base64.RawURLEncoding.EncodeToString([]byte(strings.Replace(string(decoded), `"version":`, `"unknown":1,"version":`, 1))), base64.RawURLEncoding.EncodeToString([]byte(strings.Replace(string(decoded), `"version":`, `"version":"duplicate","version":`, 1))), base64.RawURLEncoding.EncodeToString([]byte{0xff})} {
		if _, e := s.ListProjectsPage(context.Background(), p, q, bad); errorCode(e) != "invalid_argument" {
			t.Fatal("accepted bad encoding", e)
		}
	}
	for _, changed := range []domain.ProjectListQuery{{Limit: 2}, {Limit: 1, Status: "active"}, {Limit: 1, Kind: "visual"}, {Limit: 1, Q: "同"}, {Limit: 1, Sort: "name"}} {
		if _, e := s.ListProjectsPage(context.Background(), p, changed, raw); errorCode(e) != "invalid_argument" {
			t.Fatal("cursor reused with new query", e)
		}
	}
	p.TokenScope = "private-credential-must-never-encode"
	if _, e = s.ListProjectsPage(context.Background(), p, q, ""); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
}
func TestProjectListCatalogChangesInvalidateEvenUnmatchedRows(t *testing.T) {
	s, p := projectListFixture(t)
	projectListSeed(t, s, p, 3)
	ctx := context.Background()
	q := domain.ProjectListQuery{Limit: 1}
	id := projectPage(t, s, p, q, "").Projects[0].ID
	mutations := []string{`UPDATE projects SET name=name||'改名' WHERE id=$1`, `UPDATE projects SET status='archived' WHERE id=$1`, `UPDATE projects SET status='active' WHERE id=$1`, `UPDATE projects SET updated_at=clock_timestamp() WHERE id=$1`, `UPDATE projects SET revision=revision+1 WHERE id=$1`, `UPDATE projects SET description='returned DTO changed' WHERE id=$1`}
	for i, sql := range mutations {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			first := projectPage(t, s, p, q, "")
			if _, e := s.Pool.Exec(ctx, sql, id); e != nil {
				t.Fatal(e)
			}
			if v, e := s.ListProjectsPage(ctx, p, q, *first.NextCursor); errorCode(e) != "project_list_changed" || v.Projects != nil {
				t.Fatal(v, e)
			}
		})
	}
	first := projectPage(t, s, p, q, "")
	if _, e := s.CreateProject(ctx, p, "并发新建", "blank", ""); e != nil {
		t.Fatal(e)
	}
	if _, e := s.ListProjectsPage(ctx, p, q, *first.NextCursor); errorCode(e) != "project_list_changed" {
		t.Fatal(e)
	}
	q.Status = "active"
	first = projectPage(t, s, p, q, "")
	if first.NextCursor == nil {
		t.Fatal("fixture insufficient")
	}
	if _, e := s.Pool.Exec(ctx, `UPDATE projects SET name='不匹配目录变化',status='archived' WHERE id=$1`, id); e != nil {
		t.Fatal(e)
	}
	fresh := projectPage(t, s, p, q, "")
	if _, e := s.Pool.Exec(ctx, `UPDATE projects SET name=name||'仍归档' WHERE id=$1`, id); e != nil {
		t.Fatal(e)
	}
	if _, e := s.ListProjectsPage(ctx, p, q, *fresh.NextCursor); errorCode(e) != "project_list_changed" {
		t.Fatal("unmatched row omitted from digest", e)
	}
}
func TestProjectListFreshAuthorityAndBoundedFailure(t *testing.T) {
	for _, mode := range []string{"revoke-after-snapshot", "deadline", "membership-revision"} {
		t.Run(mode, func(t *testing.T) {
			s, p := projectListFixture(t)
			projectListSeed(t, s, p, 3)
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			if mode == "membership-revision" {
				first := projectPage(t, s, p, domain.ProjectListQuery{Limit: 1}, "")
				if _, e := s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer',revision=revision+1 WHERE user_id=$1 AND workspace_id=$2`, p.UserID, p.WorkspaceID); e != nil {
					t.Fatal(e)
				}
				if _, e := s.ListProjectsPage(ctx, p, domain.ProjectListQuery{Limit: 1}, *first.NextCursor); errorCode(e) != "project_list_changed" {
					t.Fatal(e)
				}
				if v, e := s.ListProjectsPage(ctx, p, domain.ProjectListQuery{}, ""); e != nil || len(v.Projects) != 3 {
					t.Fatal("viewer lost read", v, e)
				}
				return
			}
			lock, e := s.Pool.Begin(ctx)
			if e != nil {
				t.Fatal(e)
			}
			defer lock.Rollback(context.Background())
			if _, e = lock.Exec(ctx, `LOCK TABLE projects IN ACCESS EXCLUSIVE MODE`); e != nil {
				t.Fatal(e)
			}
			requestCtx := ctx
			if mode == "deadline" {
				var cancelRead context.CancelFunc
				requestCtx, cancelRead = context.WithTimeout(ctx, 100*time.Millisecond)
				defer cancelRead()
			}
			type result struct {
				page domain.ProjectPage
				err  error
			}
			done := make(chan result, 1)
			go func() { v, e := s.ListProjectsPage(requestCtx, p, domain.ProjectListQuery{}, ""); done <- result{v, e} }()
			if mode == "revoke-after-snapshot" {
				blocked := false
				until := time.Now().Add(3 * time.Second)
				for time.Now().Before(until) {
					if e = s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE $1::int=ANY(pg_blocking_pids(pid)) AND query LIKE '%project directory digest%')`, int64(lock.Conn().PgConn().PID())).Scan(&blocked); e != nil {
						t.Fatal(e)
					}
					if blocked {
						break
					}
					time.Sleep(10 * time.Millisecond)
				}
				if !blocked {
					t.Fatal("read never reached controlled lock after membership snapshot")
				}
				if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=clock_timestamp(),revision=revision+1 WHERE user_id=$1 AND workspace_id=$2`, p.UserID, p.WorkspaceID); e != nil {
					t.Fatal(e)
				}
				if e = lock.Commit(ctx); e != nil {
					t.Fatal(e)
				}
			}
			r := <-done
			want := "forbidden"
			if mode == "deadline" {
				want = "project_list_unavailable"
			}
			if errorCode(r.err) != want || r.page.Projects != nil || r.page.CatalogDigest != "" {
				t.Fatal("failed read published a catalog", r)
			}
		})
	}
}
func TestProjectListCrossWorkspaceAndCompleteScanBudget(t *testing.T) {
	s, p := projectListFixture(t)
	projectListSeed(t, s, p, 2)
	ctx := context.Background()
	other := p
	other.WorkspaceID = domain.ID()
	if _, e := s.Pool.Exec(ctx, `INSERT INTO workspaces(id,name) VALUES($1,'other');`, other.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'viewer')`, domain.ID(), other.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	projectListSeed(t, s, other, 1)
	first := projectPage(t, s, p, domain.ProjectListQuery{Limit: 1}, "")
	if _, e := s.ListProjectsPage(ctx, other, domain.ProjectListQuery{Limit: 1}, *first.NextCursor); errorCode(e) != "invalid_argument" {
		t.Fatal(e)
	}
	page := projectPage(t, s, other, domain.ProjectListQuery{}, "")
	if len(page.Projects) != 1 || page.Projects[0].WorkspaceID != other.WorkspaceID {
		t.Fatal(page)
	}
	if _, e := s.Pool.Exec(ctx, `UPDATE projects SET description=repeat('x',17*1024*1024) WHERE id=$1`, first.Projects[0].ID); e != nil {
		t.Fatal(e)
	}
	if v, e := s.ListProjectsPage(ctx, p, domain.ProjectListQuery{}, ""); errorCode(e) != "project_list_unavailable" || v.Projects != nil {
		t.Fatal("budget returned a partial/empty complete list", v, e)
	}
}
