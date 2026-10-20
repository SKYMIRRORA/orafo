package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"orafo/internal/domain"
)

func projectListHTTPPage(t *testing.T, w *httptest.ResponseRecorder) domain.ProjectPage {
	t.Helper()
	assertSearchHTTP(t, w, 200, "")
	var page domain.ProjectPage
	if e := json.Unmarshal(w.Body.Bytes(), &page); e != nil {
		t.Fatal(e)
	}
	return page
}
func TestProjectListHTTPMoreThan100FilterNoWritesAndLegacyCompatibility(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	if _, e := f.store.Pool.Exec(ctx, `UPDATE projects SET status='archived' WHERE id=$1`, f.project.ID); e != nil {
		t.Fatal(e)
	}
	if _, e := f.store.Pool.Exec(ctx, `INSERT INTO projects(id,workspace_id,branch_id,board_id,timeline_id,name,kind,status,updated_at) SELECT md5($1::text||':page:'||i)::uuid,$1::uuid,md5($1::text||':branch:'||i)::uuid,md5($1::text||':board:'||i)::uuid,md5($1::text||':timeline:'||i)::uuid,CASE WHEN i=1 THEN 'Old 100%_项目' ELSE '目录项目'||i END,'blank',CASE WHEN i<=5 THEN 'active' ELSE 'archived' END,CASE WHEN i<=5 THEN '2025-01-01'::timestamptz ELSE '2026-01-01'::timestamptz END FROM generate_series(1,105) i`, f.actor.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	before := f.state(t)
	legacy := asRow(t, request(f.api, "GET", "/api/v1/projects", nil, f.cookie, ""), 200)
	if len(legacy["projects"].([]any)) != 100 {
		t.Fatal("legacy shape/cap changed")
	}
	active := projectListHTTPPage(t, request(f.api, "GET", "/api/v1/projects/page?status=active&limit=3", nil, f.cookie, ""))
	if active.Scope.WorkspaceID != f.actor.WorkspaceID || active.Scope.UserID != f.actor.UserID {
		t.Fatal("scope must be actual principal", active.Scope)
	}
	if len(active.Projects) != 3 || active.MatchedCount != 5 || !active.HasMore {
		t.Fatal(active)
	}
	found := projectListHTTPPage(t, request(f.api, "GET", "/api/v1/projects/page?q="+url.QueryEscape("100%_"), nil, f.cookie, ""))
	if len(found.Projects) != 1 || found.Projects[0].Name != "Old 100%_项目" {
		t.Fatal(found)
	}
	var ids []string
	cursor, digest := "", ""
	for {
		target := "/api/v1/projects/page?limit=50"
		if cursor != "" {
			target += "&cursor=" + url.QueryEscape(cursor)
		}
		page := projectListHTTPPage(t, request(f.api, "GET", target, nil, f.cookie, ""))
		if page.MatchedCount != 106 {
			t.Fatal(page.MatchedCount)
		}
		if digest != "" && digest != page.CatalogDigest {
			t.Fatal("mixed page")
		}
		digest = page.CatalogDigest
		for _, p := range page.Projects {
			ids = append(ids, p.ID)
		}
		if page.NextCursor == nil {
			if page.HasMore {
				t.Fatal("terminal contract")
			}
			break
		}
		cursor = *page.NextCursor
		if len(ids) > 106 {
			t.Fatal("loop")
		}
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			t.Fatal("duplicate")
		}
		seen[id] = true
	}
	if len(seen) != 106 {
		t.Fatal("truncated", len(seen))
	}
	if !bytes.Equal(before, f.state(t)) {
		t.Fatal("GET changed snapshot, commands, events or runtime")
	}
}
func TestProjectListHTTPStrictQueryScopeAndStale409(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	asRow(t, request(f.api, "POST", "/api/v1/projects", domain.Row{"name": "另一项目", "kind": "audio"}, f.cookie, f.csrf), 201)
	base := "/api/v1/projects/page"
	for _, q := range []string{"unknown=1", "status=all&status=all", "limit=0", "limit=101", "limit=-1", "limit=01", "limit=+1", "limit=1.5", "limit=", "kind=", "status=", "sort=", "kind=image", "status=deleted", "sort=deadline", "cursor=%GG", "q=%FF", "q=%00", "q=line%0A", "q=" + url.QueryEscape(strings.Repeat("中", 201)), "q=one;q=two", "q=one&q=two", "cursor=x", "cursor=" + strings.Repeat("a", 8193)} {
		assertSearchHTTP(t, request(f.api, "GET", base+"?"+q, nil, f.cookie, ""), 400, "invalid_argument")
	}
	assertSearchHTTP(t, request(f.api, "GET", base, nil, nil, ""), 401, "unauthenticated")
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		if w := request(f.api, method, base, domain.Row{}, f.cookie, f.csrf); w.Code != 405 {
			t.Fatal("mutation route exposed", method, w.Code)
		}
	}
	first := projectListHTTPPage(t, request(f.api, "GET", base+"?limit=1", nil, f.cookie, ""))
	cursor := url.QueryEscape(*first.NextCursor)
	for _, q := range []string{"limit=2", "limit=1&status=active", "limit=1&kind=audio", "limit=1&sort=name", "limit=1&q=项目"} {
		assertSearchHTTP(t, request(f.api, "GET", base+"?"+q+"&cursor="+cursor, nil, f.cookie, ""), 400, "invalid_argument")
	}
	if _, e := f.store.Pool.Exec(context.Background(), `UPDATE projects SET name=name||' changed',revision=revision+1 WHERE id=$1`, f.project.ID); e != nil {
		t.Fatal(e)
	}
	stale := request(f.api, "GET", base+"?limit=1&cursor="+cursor, nil, f.cookie, "")
	assertSearchHTTP(t, stale, 409, "project_list_changed")
	if strings.Contains(stale.Body.String(), "catalogDigest") || strings.Contains(stale.Body.String(), "projects") {
		t.Fatal("stale response published partial catalog")
	}
}
func TestProjectListHTTPViewerCursorCannotCrossActorAndRevocationClearsData(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	asRow(t, request(f.api, "POST", "/api/v1/projects", domain.Row{"name": "私有名称二", "kind": "blank"}, f.cookie, f.csrf), 201)
	first := projectListHTTPPage(t, request(f.api, "GET", "/api/v1/projects/page?limit=1", nil, f.cookie, ""))
	invite := asRow(t, request(f.api, "POST", "/api/v1/invitations", domain.Row{"role": "viewer", "expiresInHours": 1}, f.cookie, f.csrf), 201)
	joined := request(f.api, "POST", "/api/v1/invitations/accept", domain.Row{"token": invite["token"], "name": "项目目录只读成员", "password": "project-list-viewer-password"}, nil, "")
	ss := asRow(t, joined, 201)
	cookie := joined.Result().Cookies()[0]
	assertSearchHTTP(t, request(f.api, "GET", "/api/v1/projects/page?limit=1&cursor="+url.QueryEscape(*first.NextCursor), nil, cookie, ""), 400, "invalid_argument")
	before := f.state(t)
	page := projectListHTTPPage(t, request(f.api, "GET", "/api/v1/projects/page", nil, cookie, ""))
	if page.Scope.UserID != domain.String(domain.DecodeRow(ss["user"]), "id") || page.Scope.WorkspaceID != f.actor.WorkspaceID {
		t.Fatal("viewer scope mislabeled", page.Scope)
	}
	empty := projectListHTTPPage(t, request(f.api, "GET", "/api/v1/projects/page?q=no-matching-project-unique", nil, cookie, ""))
	if len(empty.Projects) != 0 || empty.Scope != page.Scope {
		t.Fatal("empty page omitted actual authority", empty)
	}
	if len(page.Projects) != 2 || !bytes.Equal(before, f.state(t)) {
		t.Fatal("viewer read failed or changed state")
	}
	if _, e := f.store.Pool.Exec(context.Background(), `UPDATE memberships SET disabled_at=clock_timestamp(),revision=revision+1 WHERE user_id=$1 AND workspace_id=$2`, domain.String(domain.DecodeRow(ss["user"]), "id"), f.actor.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	w := request(f.api, "GET", "/api/v1/projects/page", nil, cookie, "")
	assertSearchHTTP(t, w, 401, "unauthenticated")
	if strings.Contains(w.Body.String(), f.project.Name) || strings.Contains(w.Body.String(), f.project.ID) {
		t.Fatal("revoked content leaked")
	}
}
func TestProjectListHTTPFreshPermissionAndUnavailableNoStore(t *testing.T) {
	for _, mode := range []string{"revoke", "deadline"} {
		t.Run(mode, func(t *testing.T) {
			f := newAssetSearchHTTPFixture(t)
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			lock, e := f.store.Pool.Begin(ctx)
			if e != nil {
				t.Fatal(e)
			}
			defer lock.Rollback(context.Background())
			if _, e = lock.Exec(ctx, `LOCK TABLE projects IN ACCESS EXCLUSIVE MODE`); e != nil {
				t.Fatal(e)
			}
			done := make(chan *httptest.ResponseRecorder, 1)
			go func() { done <- request(f.api, "GET", "/api/v1/projects/page", nil, f.cookie, "") }()
			if mode == "revoke" {
				blocked := false
				until := time.Now().Add(3 * time.Second)
				for time.Now().Before(until) {
					if e = f.store.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE $1::int=ANY(pg_blocking_pids(pid)) AND query LIKE '%project directory digest%')`, int64(lock.Conn().PgConn().PID())).Scan(&blocked); e != nil {
						t.Fatal(e)
					}
					if blocked {
						break
					}
					time.Sleep(10 * time.Millisecond)
				}
				if !blocked {
					t.Fatal("read not blocked after membership snapshot")
				}
				if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=clock_timestamp(),revision=revision+1 WHERE user_id=$1 AND workspace_id=$2`, f.actor.UserID, f.actor.WorkspaceID); e != nil {
					t.Fatal(e)
				}
				if e = lock.Commit(ctx); e != nil {
					t.Fatal(e)
				}
			}
			var w *httptest.ResponseRecorder
			select {
			case w = <-done:
			case <-ctx.Done():
				t.Fatal("bounded endpoint did not return")
			}
			status, code := 403, "forbidden"
			if mode == "deadline" {
				status, code = 503, "project_list_unavailable"
			}
			assertSearchHTTP(t, w, status, code)
			if strings.Contains(w.Body.String(), f.project.Name) || strings.Contains(w.Body.String(), "catalogDigest") {
				t.Fatal("failure published content")
			}
		})
	}
}
func TestProjectListOpenAPIPreciseCompatibleContract(t *testing.T) {
	doc := OpenAPI()
	paths := doc["paths"].(domain.Row)
	endpoint := paths["/projects/page"].(domain.Row)
	if len(endpoint) != 1 || endpoint["get"] == nil {
		t.Fatal("GET only")
	}
	get := endpoint["get"].(domain.Row)
	seen := map[string]bool{}
	for _, p := range get["parameters"].([]domain.Row) {
		name := p["name"].(string)
		if seen[name] {
			t.Fatal("duplicate param")
		}
		seen[name] = true
	}
	for _, name := range []string{"status", "kind", "q", "sort", "limit", "cursor"} {
		if !seen[name] {
			t.Fatal(name)
		}
	}
	if len(seen) != 6 {
		t.Fatal(seen)
	}
	schema := doc["components"].(domain.Row)["schemas"].(domain.Row)["ProjectPage"].(domain.Row)
	if schema["additionalProperties"] != false {
		t.Fatal("loose page DTO")
	}
	required := schema["required"].([]string)
	if len(required) != 8 {
		t.Fatal(required)
	}
	props := schema["properties"].(domain.Row)
	for _, name := range []string{"scope", "projects", "query", "nextCursor", "hasMore", "catalogDigest", "matchedCount", "checkedAt"} {
		if props[name] == nil {
			t.Fatal(name)
		}
	}
	scope := doc["components"].(domain.Row)["schemas"].(domain.Row)["ProjectListScope"].(domain.Row)
	if scope["additionalProperties"] != false || len(scope["required"].([]string)) != 2 {
		t.Fatal("authority scope must be exact", scope)
	}
	if props["projects"].(domain.Row)["maxItems"] != 100 {
		t.Fatal("unbounded DTO")
	}
	for _, code := range []string{"200", "400", "401", "403", "409", "503"} {
		if get["responses"].(domain.Row)[code] == nil {
			t.Fatal(code)
		}
	}
	if paths["/projects"].(domain.Row)["get"] == nil || paths["/projects"].(domain.Row)["post"] == nil {
		t.Fatal("legacy route replaced")
	}
}
