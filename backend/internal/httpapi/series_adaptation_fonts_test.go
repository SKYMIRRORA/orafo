package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"orafo/internal/artboard"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

func TestSeriesOutputFontsHTTPActualProfileAndCurrentScope(t *testing.T) {
	dir := os.Getenv("ORAFO_ARTBOARD_RENDERER_DIR")
	if dir == "" {
		t.Skip("actual fixed renderer required")
	}
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	renderer := &artboard.Renderer{NodePath: "/usr/local/bin/node", Directory: dir}
	profile, e := renderer.Profile(ctx)
	if e != nil {
		t.Fatal(e)
	}
	svc := harness.NewService(f.store.Pool, nil, nil)
	f.api.SeriesLocal = &harness.SeriesLocal{Repo: svc.Repo, Renderer: renderer}
	server := httptest.NewServer(f.api)
	defer server.Close()
	call := func(branch string, status int) []byte {
		t.Helper()
		req, _ := http.NewRequest("GET", server.URL+"/api/v1/projects/"+f.project.ID+"/series-adaptations/fonts?branchId="+branch, nil)
		req.AddCookie(f.cookie)
		r, e := server.Client().Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer r.Body.Close()
		raw, e := io.ReadAll(r.Body)
		if e != nil || r.StatusCode != status {
			t.Fatalf("GET %d want %d %s %v", r.StatusCode, status, raw, e)
		}
		return raw
	}
	var got harness.SeriesFontOptionsV1
	raw := call(f.project.BranchID, 200)
	if e = json.Unmarshal(raw, &got); e != nil {
		t.Fatal(e)
	}
	want := []domain.SeriesFontProofV1{}
	for _, font := range profile.Fonts {
		want = append(want, domain.SeriesFontProofV1{FontID: font.ID, SHA256: font.SHA256})
	}
	sort.Slice(want, func(i, j int) bool { return want[i].FontID < want[j].FontID })
	if got.Kind != "series-output-fonts" || got.Scope.WorkspaceID != f.actor.WorkspaceID || got.Scope.ActorID != f.actor.UserID || got.Scope.ProjectID != f.project.ID || got.Scope.BranchID != f.project.BranchID || !reflect.DeepEqual(got.Fonts, want) {
		t.Fatal(got, want)
	}
	if dir := os.Getenv("ORAFO_SERIES_HTTP_WIRE"); dir != "" {
		if e = os.MkdirAll(dir, 0755); e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, "output-fonts.json"), raw, 0644); e != nil {
			t.Fatal(e)
		}
	}
	// The existing scoped runtime reader reports an unavailable branch as 503;
	// it is not a typed not_found receipt and cannot permit any resubmission.
	var unavailable map[string]any
	if e = json.Unmarshal(call(domain.ID(), 503), &unavailable); e != nil || unavailable["code"] != "BRANCH_UNAVAILABLE" || unavailable["fonts"] != nil {
		t.Fatal("foreign branch exposed scoped font proof", unavailable, e)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	call(f.project.BranchID, 200)
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	call(f.project.BranchID, 401)
}
