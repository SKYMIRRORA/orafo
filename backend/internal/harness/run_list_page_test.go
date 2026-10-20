package harness

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestRunListCursorRejectsMalformedAndCrossScope(t *testing.T) {
	base := runListCursor{Version: 1, Workspace: uuid.NewString(), Project: uuid.NewString(), Branch: uuid.NewString(), CreatedAt: time.Now().UTC(), ID: uuid.NewString()}
	encode := func(v any) string { return base64.RawURLEncoding.EncodeToString(marshal(v)) }
	if actual, err := decodeRunListCursor(encode(base), base.Workspace, base.Project, base.Branch); err != nil || actual.ID != base.ID || !actual.CreatedAt.Equal(base.CreatedAt) {
		t.Fatal("valid original cursor rejected", actual, err)
	}
	for name, raw := range map[string]string{"base64": "not!base64", "oversize": strings.Repeat("A", 1025), "unknown-field": encode(map[string]any{"v": 1, "w": base.Workspace, "p": base.Project, "b": base.Branch, "t": base.CreatedAt, "id": base.ID, "authority": "owner"}), "trailing-json": base64.RawURLEncoding.EncodeToString(append(marshal(base), []byte(` {}`)...))} {
		t.Run(name, func(t *testing.T) {
			if _, err := decodeRunListCursor(raw, base.Workspace, base.Project, base.Branch); err == nil {
				t.Fatal("malformed cursor accepted")
			}
		})
	}
	for _, scope := range [][3]string{{uuid.NewString(), base.Project, base.Branch}, {base.Workspace, uuid.NewString(), base.Branch}, {base.Workspace, base.Project, ""}} {
		if _, err := decodeRunListCursor(encode(base), scope[0], scope[1], scope[2]); err == nil {
			t.Fatal("cursor crossed workspace, project or branch")
		}
	}
	for _, invalid := range []string{"0", "101", "1.5", "abc", "-1"} {
		if _, err := runListLimit(invalid); err == nil {
			t.Fatal("invalid page limit accepted", invalid)
		}
	}
}

func TestRunListHTTPRecovers245RunsWithStableTiesAndFilteredPages(t *testing.T) {
	started := time.Now()
	f := newPromptFixture(t) // Random schema; no shared projects or services.
	ctx := context.Background()
	stamp := time.Date(2026, 1, 1, 0, 0, 0, 123000, time.UTC)
	expected := map[string]bool{}
	insert := func(created time.Time, branch string, hidden bool) string {
		run := Run{ID: uuid.NewString(), SessionID: uuid.NewString(), Scope: f.scope, Goal: "synthetic long-film history", Modality: "image", Mode: "delegate", State: Queued, Revision: 1, PlanRevision: 1}
		run.Scope.BranchID = branch
		var data map[string]any
		if err := json.Unmarshal(marshal(run), &data); err != nil {
			t.Fatal(err)
		}
		if hidden {
			data["personalAgent"] = map[string]any{}
		}
		if _, err := f.s.Pool.Exec(ctx, `INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data,created_at) VALUES($1,$2,$3,$4,$5,'queued',$6,$7)`, run.ID, f.p.WorkspaceID, f.project.ID, f.p.UserID, run.SessionID, marshal(data), created); err != nil {
			t.Fatal(err)
		}
		return run.ID
	}
	for i := 0; i < 245; i++ {
		expected[insert(stamp, f.project.BranchID, false)] = true
	}
	for i := 0; i < 12; i++ {
		insert(stamp.Add(time.Hour), f.project.BranchID, true)
	}
	insert(stamp.Add(2*time.Hour), uuid.NewString(), false)
	cursor, pages := "", 0
	seen := map[string]bool{}
	newer := ""
	for {
		path := "/runs?projectId=" + f.project.ID + "&branchId=" + f.project.BranchID + "&limit=10&cursor=" + url.QueryEscape(cursor)
		response := f.http("GET", path, nil)
		if response.Code != 200 {
			t.Fatal(response.Code, response.Body.String())
		}
		var page RunListPage
		if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		pages++
		if pages == 1 {
			if len(page.Runs) != 10 || page.NextCursor == "" {
				t.Fatal("hidden rows consumed the visible page or became its cursor")
			}
			// Concurrent new work belongs to a new first-page read, never a
			// repeated/reordered record in this existing keyset traversal.
			newer = insert(stamp.Add(3*time.Hour), f.project.BranchID, false)
		}
		for _, run := range page.Runs {
			if !expected[run.ID] || seen[run.ID] || run.Scope.BranchID != f.project.BranchID {
				t.Fatal("duplicate, new, hidden or cross-branch row in traversal", run.ID)
			}
			seen[run.ID] = true
		}
		if page.NextCursor == "" {
			break
		}
		if page.NextCursor == cursor || pages > 30 {
			t.Fatal("pagination failed to advance")
		}
		cursor = page.NextCursor
	}
	if len(seen) != 245 {
		t.Fatal("old tasks beyond the latest hundred disappeared", len(seen))
	}
	if pages != 25 {
		t.Fatal("hidden rows changed the visible page count", pages)
	}
	first := f.http("GET", "/runs?projectId="+f.project.ID+"&branchId="+f.project.BranchID, nil)
	var refreshed RunListPage
	if json.Unmarshal(first.Body.Bytes(), &refreshed) != nil || first.Code != 200 || len(refreshed.Runs) == 0 || refreshed.Runs[0].ID != newer {
		t.Fatal("fresh traversal did not observe newly created Run", first.Body.String())
	}
	for _, path := range []string{"/runs?projectId=" + f.project.ID + "&limit=101", "/runs?projectId=" + f.project.ID + "&cursor=" + url.QueryEscape(cursor)} {
		if got := f.http("GET", path, nil); got.Code != 400 {
			t.Fatal("invalid limit/cross-branch cursor accepted", got.Code, got.Body.String())
		}
	}
	var attempts, outbox int
	if err := f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM runtime_outbox)`).Scan(&attempts, &outbox); err != nil || attempts != 0 || outbox != 0 || f.calls.Load() != 0 {
		t.Fatal("read-only paging created execution work", attempts, outbox, f.calls.Load(), err)
	}
	t.Logf("245 visible Runs plus hidden/other-branch rows: %d pages, %s; no execution work", pages, time.Since(started))
}

func TestRunListHTTPPrivateRowsNeverBecomeCursorAnchors(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	other := uuid.NewString()
	if _, err := f.s.Pool.Exec(ctx, `INSERT INTO users(id,name,password_hash) VALUES($1,'private-list-peer','synthetic-unused')`, other); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'editor')`, uuid.NewString(), f.p.WorkspaceID, other); err != nil {
		t.Fatal(err)
	}
	stamp := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	insert := func(actor, kind string, created time.Time) string {
		run := Run{ID: uuid.NewString(), SessionID: uuid.NewString(), Scope: f.scope, Goal: "private pagination fixture", Modality: "image", Mode: "delegate", State: Queued, Revision: 1, PlanRevision: 1}
		run.Scope.ActorID = actor
		var raw map[string]any
		if err := json.Unmarshal(marshal(run), &raw); err != nil {
			t.Fatal(err)
		}
		if kind == "personalImageProposalId" {
			raw[kind] = uuid.NewString()
		} else if kind != "" {
			raw[kind] = map[string]any{}
		}
		if _, err := f.s.Pool.Exec(ctx, `INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data,created_at) VALUES($1,$2,$3,$4,$5,'queued',$6,$7)`, run.ID, f.p.WorkspaceID, f.project.ID, actor, run.SessionID, marshal(raw), created); err != nil {
			t.Fatal(err)
		}
		return run.ID
	}
	visible := map[string]bool{
		insert(f.p.UserID, "", stamp):                        true,
		insert(other, "", stamp):                             true, // Ordinary collaborative Runs remain readable.
		insert(f.p.UserID, "personalImageProposalId", stamp): true,
	}
	hidden := []string{insert(f.p.UserID, "personalAgent", stamp.Add(time.Hour))}
	// More than two raw batches, all newer than the visible records. Keep all
	// existing HTTP policies involved: personal roots/children and the three
	// protected proposal types (including invalid saved selections).
	for i := 0; i < 225; i++ {
		kind := []string{"personalAgent", "personalImageProposalId", "filmSelection", "storyOutlineSelection", "textRevisionSelection"}[i%5]
		hidden = append(hidden, insert(other, kind, stamp.Add(time.Hour+time.Duration(i)*time.Second)))
	}
	cursor, seen, pages := "", map[string]bool{}, 0
	for {
		w := f.http("GET", "/runs?projectId="+f.project.ID+"&branchId="+f.project.BranchID+"&limit=1&cursor="+url.QueryEscape(cursor), nil)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		var page RunListPage
		if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil || len(page.Runs) != 1 {
			t.Fatal("hidden history prevented a complete visible page", err, w.Body.String())
		}
		pages++
		for _, run := range page.Runs {
			if !visible[run.ID] || seen[run.ID] {
				t.Fatal("private, duplicate or missing visible Run", run.ID)
			}
			seen[run.ID] = true
		}
		if page.NextCursor == "" {
			break
		}
		anchor, err := decodeRunListCursor(page.NextCursor, f.p.WorkspaceID, f.project.ID, f.project.BranchID)
		if err != nil || !visible[anchor.ID] || !anchor.CreatedAt.Equal(stamp) {
			t.Fatal("cursor disclosed a hidden Run identity or timestamp", anchor, err)
		}
		decoded, err := base64.RawURLEncoding.DecodeString(page.NextCursor)
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range hidden {
			if strings.Contains(w.Body.String(), id) || strings.Contains(string(decoded), id) {
				t.Fatal("hidden identity disclosed through list/cursor", id)
			}
		}
		if pages > len(visible) || page.NextCursor == cursor {
			t.Fatal("visibility traversal did not advance")
		}
		cursor = page.NextCursor
	}
	if len(seen) != len(visible) || pages != len(visible) {
		t.Fatal("cross-actor ordinary or same-owner child was hidden", seen)
	}
	// A project consisting only of hidden rows yields no boundary to disclose.
	for id := range visible {
		if _, err := f.s.Pool.Exec(ctx, `UPDATE runtime_runs SET data=data||'{"personalAgent":{}}'::jsonb WHERE id=$1`, id); err != nil {
			t.Fatal(err)
		}
	}
	w := f.http("GET", "/runs?projectId="+f.project.ID+"&branchId="+f.project.BranchID+"&limit=1", nil)
	var empty RunListPage
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &empty) != nil || len(empty.Runs) != 0 || empty.NextCursor != "" {
		t.Fatal("all-hidden history disclosed a cursor or failed to terminate", w.Code, w.Body.String())
	}
}

func TestRunListVisibilityReleasesConnectionAndHonorsCancellation(t *testing.T) {
	f := newPromptFixture(t)
	config := f.s.Pool.Config()
	config.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	run := Run{ID: uuid.NewString(), SessionID: uuid.NewString(), Scope: f.scope, Goal: "closed row cursor fixture", Modality: "text", Mode: "discuss", State: Queued, Revision: 1, PlanRevision: 1}
	if err := f.a.Repo.Create(context.Background(), run); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(pool)
	checked := 0
	_, err = repo.ListBranchPage(ctx, f.p.WorkspaceID, f.project.ID, f.project.BranchID, "", 1, func(Run) bool {
		var one int
		if err := pool.QueryRow(ctx, `SELECT 1`).Scan(&one); err != nil || one != 1 {
			t.Fatal("visibility callback nested under an open raw cursor", one, err)
		}
		checked++
		cancel()
		return false
	})
	if !errors.Is(err, context.Canceled) || checked != 1 {
		t.Fatal("hidden scanning did not honor cancellation", checked, err)
	}
}
