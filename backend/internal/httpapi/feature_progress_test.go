package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"orafo/internal/data"
)

func featureTestRequest(role, tokenScope, route string, developer bool) *http.Request {
	r := httptest.NewRequest(http.MethodGet, route, nil)
	if role == "" {
		return r
	}
	ss := data.Session{Principal: data.Principal{UserID: "user", WorkspaceID: "workspace", Role: role, TokenScope: tokenScope}, Role: role, Developer: developer}
	return r.WithContext(context.WithValue(r.Context(), sessionKey, ss))
}

func featureFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{"docs/design/feature-progress", "scripts/templates"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, path), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("README.md", "# Real progress\n")
	write("VERSION", "0.4.0\n")
	write("scripts/templates/feature-progress.html", "template")
	p := map[string]any{"generatedAt": "2026-10-24T00:00:00Z", "version": "0.4.0", "sources": []featureSource{{Path: "README.md", Label: "使用说明", SHA256: featureHash([]byte("# Real progress\n"))}}, "templateSha256": featureHash([]byte("template")), "modules": []map[string]string{{"name": "真实模块", "progress": "有边界"}}}
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	write("docs/design/feature-progress/snapshot.json", string(b))
	t.Setenv("ORAFO_FEATURES_ROOT", root)
	return root
}

func TestFeatureProgressDeveloperSessionOnly(t *testing.T) {
	// A denied request must never touch storage, even without a configured root.
	for _, role := range []string{"", "viewer", "editor", "owner"} {
		for _, scope := range []string{"", "read", "write"} {
			for _, developer := range []bool{false, true} {
				if role != "" && developer && scope == "" {
					continue
				}
				for _, source := range []bool{false, true} {
					rec := httptest.NewRecorder()
					r := featureTestRequest(role, scope, "/api/v1/feature-progress", developer)
					if source {
						(&Server{}).featureProgressSource(rec, r)
					} else {
						(&Server{}).featureProgress(rec, r)
					}
					if rec.Code != http.StatusForbidden || !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") {
						t.Fatalf("%s %s developer=%v source=%v: %d %s", role, scope, developer, source, rec.Code, rec.Body.String())
					}
				}
			}
		}
	}
}

func TestFeatureProgressOwnerRoleDoesNotReplaceDeveloper(t *testing.T) {
	featureFixture(t)
	for _, role := range []string{"", "viewer", "editor", "owner"} {
		for _, tokenScope := range []string{"", "read", "write"} {
			for _, developer := range []bool{false, true} {
				for _, source := range []bool{false, true} {
					r := featureTestRequest(role, tokenScope, "/api/v1/feature-progress/source?index=0&path=README.md&sha256="+featureHash([]byte("# Real progress\n")), developer)
					rec := httptest.NewRecorder()
					if source {
						(&Server{}).featureProgressSource(rec, r)
					} else {
						(&Server{}).featureProgress(rec, r)
					}
					want := http.StatusForbidden
					if role != "" && developer && tokenScope == "" {
						want = http.StatusOK
					}
					if rec.Code != want || !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") {
						t.Fatalf("role=%q scope=%q developer=%v source=%v: got %d, want %d", role, tokenScope, developer, source, rec.Code, want)
					}
				}
			}
		}
	}
}

func TestFeatureProgressReadsOriginalAndRejectsStaleSources(t *testing.T) {
	root := featureFixture(t)
	s := &Server{}
	read := func(source bool) *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		r := featureTestRequest("editor", "", "/api/v1/feature-progress/source?index=0&path=README.md&sha256="+featureHash([]byte("# Real progress\n")), true)
		if source {
			s.featureProgressSource(rec, r)
		} else {
			s.featureProgress(rec, r)
		}
		return rec
	}
	if rec := read(false); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"status":"current"`) || !strings.Contains(rec.Body.String(), "真实模块") {
		t.Fatal(rec.Code, rec.Body.String())
	}
	if rec := read(true); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Real progress") {
		t.Fatal(rec.Code, rec.Body.String())
	}
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("new private prose"), 0600); err != nil {
		t.Fatal(err)
	}
	if rec := read(false); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"status":"stale"`) {
		t.Fatal(rec.Code, rec.Body.String())
	}
	if rec := read(true); rec.Code != 409 || strings.Contains(rec.Body.String(), "new private prose") {
		t.Fatal(rec.Code, rec.Body.String())
	}
}

func TestFeatureProgressCannotBrowseFiles(t *testing.T) {
	root := featureFixture(t)
	for _, name := range []string{"../secret", "docs/../../secret", "C:/secret", "docs\\secret", "/secret", "./README.md", "docs//secret"} {
		if _, err := featureRead(root, name); err == nil {
			t.Fatalf("unsafe source read: %s", name)
		}
	}
	for _, index := range []string{"-1", "1", "NaN", "../../.env", ""} {
		rec := httptest.NewRecorder()
		(&Server{}).featureProgressSource(rec, featureTestRequest("editor", "", "/api/v1/feature-progress/source?index="+index, true))
		if rec.Code != 404 {
			t.Fatal(index, rec.Code, rec.Body.String())
		}
	}
	b, p, err := featureLoad(root)
	if err != nil {
		t.Fatal(err)
	}
	_ = b
	p.Sources[0] = featureSource{Path: "secret.json", SHA256: featureHash([]byte("private"))}
	b, _ = json.Marshal(p)
	if err := os.WriteFile(filepath.Join(root, "docs/design/feature-progress/snapshot.json"), b, 0600); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	(&Server{}).featureProgressSource(rec, featureTestRequest("editor", "", "/api/v1/feature-progress/source?index=0&path=secret.json&sha256="+featureHash([]byte("private")), true))
	if rec.Code != 403 {
		t.Fatal(rec.Code, rec.Body.String())
	}
}

func TestFeatureProgressBindsSourceIdentityAndVersion(t *testing.T) {
	root := featureFixture(t)
	rec := httptest.NewRecorder()
	(&Server{}).featureProgressSource(rec, featureTestRequest("editor", "", "/api/v1/feature-progress/source?index=0&path=OTHER.md&sha256="+featureHash([]byte("# Real progress\n")), true))
	if rec.Code != 409 || strings.Contains(rec.Body.String(), "Real progress") {
		t.Fatal(rec.Code, rec.Body.String())
	}
	_, p, err := featureLoad(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("# Real progress\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if status, changed := featureFreshness(root, p); status != "current" {
		t.Fatal(status, changed)
	}
	if err := os.WriteFile(filepath.Join(root, "VERSION"), []byte("0.5.0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if status, changed := featureFreshness(root, p); status != "stale" || len(changed) != 1 || changed[0] != "发行版本" {
		t.Fatal(status, changed)
	}
}
