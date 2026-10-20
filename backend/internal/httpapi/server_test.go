package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func testAPI(t *testing.T) (*Server, *data.Store) {
	t.Helper()
	url := os.Getenv("ORAFO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set ORAFO_TEST_DATABASE_URL for real HTTP+PostgreSQL tests")
	}
	ctx := context.Background()
	admin, e := pgxpool.New(ctx, url)
	if e != nil {
		t.Fatal(e)
	}
	schema := "http_" + domain.ID()[:8]
	if _, e = admin.Exec(ctx, "CREATE SCHEMA "+schema); e != nil {
		t.Fatal(e)
	}
	cfg, _ := pgxpool.ParseConfig(url)
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	store := &data.Store{Pool: pool}
	t.Cleanup(func() { pool.Close(); admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); admin.Close() })
	if e = store.Migrate(ctx, filepath.Join("..", "..", "migrations")); e != nil {
		t.Fatal(e)
	}
	return New(store, &assets.Service{Store: store, Root: t.TempDir()}), store
}
func request(api *Server, method, path string, body any, cookie *http.Cookie, csrf string) *httptest.ResponseRecorder {
	var b io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		b = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, b)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	api.ServeHTTP(w, req)
	return w
}
func asRow(t *testing.T, w *httptest.ResponseRecorder, want int) domain.Row {
	t.Helper()
	if w.Code != want {
		t.Fatalf("HTTP %d want %d: %s", w.Code, want, w.Body.String())
	}
	r := domain.Row{}
	if e := json.Unmarshal(w.Body.Bytes(), &r); e != nil {
		t.Fatal(e)
	}
	return r
}
func TestHTTPAuthenticationUploadAndEditableDelivery(t *testing.T) {
	api, store := testAPI(t)
	status := asRow(t, request(api, "GET", "/api/v1/auth/status", nil, nil, ""), 200)
	if status["needsSetup"] != true {
		t.Fatal("fresh schema not setup")
	}
	asRow(t, request(api, "GET", "/api/v1/projects", nil, nil, ""), 401)
	setupW := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "测试制作人", "password": "local-test-password"}, nil, "")
	ss := asRow(t, setupW, 201)
	cookies := setupW.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly {
		t.Fatal("session cookie must be HttpOnly")
	}
	cookie := cookies[0]
	csrf := domain.String(ss, "csrfToken")
	asRow(t, request(api, "POST", "/api/v1/projects", domain.Row{"name": "未授权", "kind": "blank"}, cookie, ""), 403)
	project := asRow(t, request(api, "POST", "/api/v1/projects", domain.Row{"name": "文字和图片作品", "kind": "visual"}, cookie, csrf), 201)
	id := domain.String(project, "id")
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.RGBA{uint8(x * 30), uint8(y * 30), 90, 255})
		}
	}
	var original bytes.Buffer
	if e := png.Encode(&original, img); e != nil {
		t.Fatal(e)
	}
	upload := func(entity string, op string) domain.Row {
		var b bytes.Buffer
		m := multipart.NewWriter(&b)
		f, _ := m.CreateFormFile("file", "真正素材.png")
		f.Write(original.Bytes())
		if entity != "" {
			m.WriteField("entityId", entity)
		}
		m.Close()
		req := httptest.NewRequest("POST", "/api/v1/projects/"+id+"/assets", &b)
		req.AddCookie(cookie)
		req.Header.Set("X-CSRF-Token", csrf)
		req.Header.Set("Idempotency-Key", op)
		req.Header.Set("Content-Type", m.FormDataContentType())
		w := httptest.NewRecorder()
		api.ServeHTTP(w, req)
		return asRow(t, w, 201)
	}
	uploaded := upload("", "stable-original")
	replayed := upload("", "stable-original")
	a := domain.DecodeRow(uploaded["asset"])
	take := domain.DecodeRow(uploaded["take"])
	if domain.String(domain.DecodeRow(replayed["asset"]), "id") != domain.String(a, "id") {
		t.Fatal("upload retry duplicated asset")
	}
	if take["selected"] != false {
		t.Fatal("candidate auto-selected")
	}
	assetID, entityID := domain.String(a, "id"), domain.String(uploaded, "entityId")
	download := request(api, "GET", "/api/v1/assets/"+assetID+"/file", nil, cookie, "")
	if download.Code != 200 || !bytes.Equal(download.Body.Bytes(), original.Bytes()) {
		t.Fatal("immutable asset bytes differ")
	}
	user := domain.DecodeRow(ss["user"])
	workspace := domain.DecodeRow(ss["workspace"])
	command := func(kind string, payload domain.Row, rev map[string]int64) domain.Row {
		return domain.Row{"commandId": domain.ID(), "type": kind, "schemaVersion": 1, "workspaceId": workspace["id"], "projectId": id, "branchId": project["branchId"], "actor": domain.Row{"kind": "user", "id": user["id"]}, "scope": domain.Row{"entityIds": []string{entityID}}, "expectedRevisions": rev, "payload": payload, "correlationId": domain.ID()}
	}
	asRow(t, request(api, "POST", "/api/v1/projects/"+id+"/commands", command("take.select", domain.Row{"id": take["id"]}, map[string]int64{domain.String(take, "id"): 1, entityID: 1}), cookie, csrf), 200)
	asRow(t, request(api, "POST", "/api/v1/projects/"+id+"/commands", command("asset.import", domain.Row{}, nil), cookie, csrf), 403)
	upload(entityID, "second-candidate")
	snap, e := store.Snapshot(context.Background(), data.Principal{UserID: domain.String(user, "id"), WorkspaceID: domain.String(workspace, "id"), Role: "owner"}, id)
	if e != nil {
		t.Fatal(e)
	}
	selected := 0
	for _, tk := range snap.Takes {
		if tk["selected"] == true {
			selected++
			if tk["id"] != take["id"] {
				t.Fatal("new candidate changed manual selection")
			}
		}
	}
	if selected != 1 {
		t.Fatal("selection not retained")
	}
	asRow(t, request(api, "POST", "/api/v1/projects/"+id+"/commands", httpLeaseCommand(t, api, cookie, csrf, command("caption.upsert", domain.Row{"startTick": 0, "endTick": 1600, "text": "真正可编辑的字幕"}, nil)), cookie, csrf), 200)
	caption := request(api, "GET", "/api/v1/projects/"+id+"/export?format=srt", nil, cookie, "")
	if !strings.Contains(caption.Body.String(), "00:00:00,000 --> 00:00:01,600\n真正可编辑的字幕") {
		t.Fatal(caption.Body.String())
	}
	archive := request(api, "GET", "/api/v1/projects/"+id+"/export?format=zip", nil, cookie, "")
	if archive.Code != 200 {
		t.Fatal(archive.Body.String())
	}
	z, e := zip.NewReader(bytes.NewReader(archive.Body.Bytes()), int64(archive.Body.Len()))
	if e != nil {
		t.Fatal(e)
	}
	found := map[string]bool{}
	for _, f := range z.File {
		found[f.Name] = true
	}
	if !found["project.orafo.json"] || !found["manifest.json"] || !found["captions.srt"] {
		t.Fatalf("archive lacks editable sources: %v", found)
	}
	asRow(t, request(api, "POST", "/api/v1/auth/logout", domain.Row{}, cookie, csrf), 200)
	asRow(t, request(api, "GET", "/api/v1/assets/"+assetID+"/file", nil, cookie, ""), 401)
}
func TestAssetPathContainmentAndCaptionOrdering(t *testing.T) {
	s := &assets.Service{Root: t.TempDir()}
	if _, e := s.Path("../../outside"); e == nil {
		t.Fatal("path traversal accepted")
	}
	captions := Captions([]domain.Row{{"startTick": 2000, "endTick": 3000, "text": "B"}, {"startTick": 0, "endTick": 1000, "text": "A"}}, "vtt")
	if !strings.HasPrefix(captions, "WEBVTT\n\n1\n00:00:00.000") {
		t.Fatal(captions)
	}
}
