package httpapi

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func TestAssetFilePrivateCacheAndRangeRecheckAuthority(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "asset-cache-owner", "password": "local-cache-password"}, nil, "")
	ss := asRow(t, setup, http.StatusCreated)
	cookie := setup.Result().Cookies()[0]
	p := data.Principal{UserID: domain.String(domain.DecodeRow(ss["user"]), "id"), WorkspaceID: domain.String(domain.DecodeRow(ss["workspace"]), "id"), Role: "owner"}
	project, err := store.CreateProject(ctx, p, "private-cache-test", "visual", "")
	if err != nil {
		t.Fatal(err)
	}
	var content bytes.Buffer
	if err = png.Encode(&content, image.NewRGBA(image.Rect(0, 0, 16, 10))); err != nil {
		t.Fatal(err)
	}
	asset, _, err := api.Assets.RegisterOperation(ctx, p, project.ID, "", domain.ID(), "private.png", "", bytes.NewReader(content.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/assets/" + asset.ID + "/file"
	etag := `"` + asset.SHA256 + `"`
	for _, tc := range []struct {
		name, method, rangeHeader, ifNoneMatch string
		status, size                           int
	}{
		{"full", "GET", "", "", 200, content.Len()},
		{"range", "GET", "bytes=0-9", "", 206, 10},
		{"not_modified", "GET", "", etag, 304, 0},
		{"invalid_range", "GET", "bytes=999999-", "", 416, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, path, nil)
			req.AddCookie(cookie)
			req.Header.Set("Range", tc.rangeHeader)
			req.Header.Set("If-None-Match", tc.ifNoneMatch)
			w := httptest.NewRecorder()
			api.ServeHTTP(w, req)
			if w.Code != tc.status || tc.size >= 0 && w.Body.Len() != tc.size {
				t.Fatalf("status/bytes = %d/%d, want %d/%d", w.Code, w.Body.Len(), tc.status, tc.size)
			}
			if got := w.Result().Header.Get("Cache-Control"); got != "private, no-store" {
				t.Fatalf("private byte response can be cached: %q", got)
			}
			if tc.status != http.StatusRequestedRangeNotSatisfiable && w.Result().Header.Get("ETag") != etag {
				t.Fatal("original byte identity changed", w.Header())
			}
			if tc.status == http.StatusPartialContent && (!bytes.Equal(w.Body.Bytes(), content.Bytes()[:10]) || !strings.HasPrefix(w.Header().Get("Content-Range"), "bytes 0-9/")) {
				t.Fatal("partial original bytes or range changed")
			}
		})
	}
	other, err := store.Register(ctx, "asset-cache-other", "local-other-password")
	if err != nil {
		t.Fatal(err)
	}
	if w := request(api, "GET", path, nil, &http.Cookie{Name: "orafo_session", Value: other.Token}, ""); w.Code != http.StatusNotFound || w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("other account did not recheck asset scope", w.Code, w.Header())
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); err != nil {
		t.Fatal(err)
	}
	if w := request(api, "GET", path, nil, cookie, ""); w.Code != http.StatusUnauthorized || w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("revoked author did not recheck authority", w.Code, w.Header())
	}
}
