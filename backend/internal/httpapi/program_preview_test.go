package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"orafo/internal/domain"
	"orafo/internal/media"
)

func TestProgramPreviewStrictBodyAndOpenAPI(t *testing.T) {
	branch, id := domain.ID(), domain.ID()
	valid := `{"branchId":"` + branch + `","planDigest":"` + strings.Repeat("a", 64) + `","requestId":"` + id + `"}`
	r := httptest.NewRequest("POST", "/prepare", strings.NewReader(valid))
	got, e := decodeProgramPreviewRequest(httptest.NewRecorder(), r)
	if e != nil || got.BranchID != branch || got.RequestID != id {
		t.Fatal(got, e)
	}
	bad := map[string]string{
		"duplicate": strings.Replace(valid, `"branchId":`, `"branchId":"`+branch+`","branchId":`, 1),
		"case":      strings.Replace(valid, "branchId", "BranchId", 1),
		"unknown":   strings.TrimSuffix(valid, "}") + `,"mode":"low"}`,
		"missing":   `{"branchId":"` + branch + `"}`,
		"null":      "null", "array": "[]", "null-field": strings.Replace(valid, `"`+id+`"`, `null`, 1),
		"numeric": strings.Replace(valid, `"`+id+`"`, `123`, 1),
		"extra":   valid + `{}`, "bad-utf8": valid + string([]byte{0xff}),
		"oversize": valid + strings.Repeat(" ", 4097), "uppercase-digest": strings.ReplaceAll(valid, strings.Repeat("a", 64), strings.Repeat("A", 64)),
	}
	for name, raw := range bad {
		t.Run(name, func(t *testing.T) {
			_, e := decodeProgramPreviewRequest(httptest.NewRecorder(), httptest.NewRequest("POST", "/prepare", strings.NewReader(raw)))
			if de, ok := e.(*domain.Error); !ok || de.Code != "invalid_argument" {
				t.Fatal("invalid input accepted", e)
			}
		})
	}
	if _, e = decodeProgramPreviewRequest(httptest.NewRecorder(), httptest.NewRequest("POST", "/prepare?mode=final", strings.NewReader(valid))); e == nil {
		t.Fatal("query body mixture accepted")
	}
	api := OpenAPI()
	schemas := api["components"].(domain.Row)["schemas"].(domain.Row)
	schema := schemas["ProgramPreviewResponse"].(domain.Row)
	if schema["additionalProperties"] != false {
		t.Fatal("open response DTO")
	}
	properties := schema["properties"].(domain.Row)
	required := schema["required"].([]string)
	for i := 0; i < reflect.TypeOf(domain.ProgramPreviewResponse{}).NumField(); i++ {
		name := reflect.TypeOf(domain.ProgramPreviewResponse{}).Field(i).Tag.Get("json")
		if _, ok := properties[name]; !ok {
			t.Fatal("missing response field", name)
		}
		found := false
		for _, r := range required {
			found = found || r == name
		}
		if !found {
			t.Fatal("optional response field", name)
		}
	}
	if properties["kind"].(domain.Row)["const"] != "program" || properties["rendition"].(domain.Row)["const"] != domain.ProgramPreviewRendition {
		t.Fatal("kind/rendition not explicit")
	}
	paths := api["paths"].(domain.Row)
	base := "/projects/{projectID}/render-preview/program"
	for suffix, methods := range map[string][]string{"/prepare": {"post"}, "/tickets/{ticketID}": {"get", "delete"}, "/requests/{requestID}": {"get", "delete"}, "/tickets/{ticketID}/file": {"get"}} {
		item := paths[base+suffix].(domain.Row)
		for _, m := range methods {
			op := item[m].(domain.Row)
			if _, ok := op["responses"]; !ok {
				t.Fatal("missing responses", suffix, m)
			}
			if strings.Contains(suffix, "{") {
				params := op["parameters"].([]domain.Row)
				seen := map[string]bool{}
				for _, p := range params {
					if p["required"] == true {
						seen[p["name"].(string)] = true
					}
				}
				if !seen["branchId"] || (!seen["ticketID"] && !seen["requestID"]) {
					t.Fatal("missing exact path/query identity", suffix)
				}
			}
		}
	}
	file := paths[base+"/tickets/{ticketID}/file"].(domain.Row)["get"].(domain.Row)["responses"].(domain.Row)
	if _, ok := file["206"].(domain.Row)["content"].(domain.Row)["video/mp4"]; !ok {
		t.Fatal("wrong content type")
	}
	if _, ok := paths["/projects/{projectID}/render-preview/audio/prepare"]; !ok {
		t.Fatal("old audio removed")
	}
}

func programHTTPState(t *testing.T, f assetSearchHTTPFixture) []byte {
	t.Helper()
	basis := f.state(t)
	var rows []byte
	if e := f.store.Pool.QueryRow(context.Background(), `SELECT json_build_object('exports',(SELECT count(*) FROM media_exports),'assets',(SELECT count(*) FROM assets),'takes',(SELECT count(*) FROM takes),'projects',(SELECT count(*) FROM projects))`).Scan(&rows); e != nil {
		t.Fatal(e)
	}
	return append(basis, rows...)
}
func programHTTPResponse(t *testing.T, w *httptest.ResponseRecorder) domain.ProgramPreviewResponse {
	t.Helper()
	if w.Code != 200 && w.Code != 202 {
		t.Fatalf("program HTTP %d: %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("preview response cached")
	}
	var v domain.ProgramPreviewResponse
	d := json.NewDecoder(bytes.NewReader(w.Body.Bytes()))
	d.DisallowUnknownFields()
	if e := d.Decode(&v); e != nil {
		t.Fatal(e)
	}
	if v.SchemaVersion != 1 || v.Kind != "program" || v.Rendition != domain.ProgramPreviewRendition || !domain.ValidID(v.RequestID) || !domain.ValidID(v.TicketID) || !strings.Contains(v.StatusURL, "/render-preview/program/") {
		t.Fatalf("wrong program DTO %+v", v)
	}
	if (v.Status == "ready") != (v.Proxy != nil) {
		t.Fatal("proxy status mismatch")
	}
	return v
}
func awaitProgramHTTP(t *testing.T, f assetSearchHTTPFixture, v domain.ProgramPreviewResponse, cookie *http.Cookie) domain.ProgramPreviewResponse {
	t.Helper()
	deadline := time.Now().Add(25 * time.Second)
	for v.Status == "preparing" && time.Now().Before(deadline) {
		time.Sleep(25 * time.Millisecond)
		v = programHTTPResponse(t, request(f.api, "GET", v.StatusURL, nil, cookie, ""))
	}
	if v.Status != "ready" || v.Proxy == nil {
		t.Fatalf("actual program calculation failed: %+v reason=%+v", v, v.Reason)
	}
	return v
}
func programRangeRequest(f assetSearchHTTPFixture, path string, cookie *http.Cookie, headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", path, nil)
	if cookie != nil {
		r.AddCookie(cookie)
	}
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	f.api.ServeHTTP(w, r)
	return w
}

func TestProgramPreviewHTTPRealFileParityRangeIdentityAndNoDomainWrites(t *testing.T) {
	f := planHTTPFixture(t)
	before := programHTTPState(t, f)
	p := getPlanHTTP(t, f).Plan
	base := "/api/v1/projects/" + f.project.ID + "/render-preview/program"
	query := "?branchId=" + f.project.BranchID
	id := domain.ID()
	body := domain.Row{"branchId": f.project.BranchID, "planDigest": p.PlanDigest, "requestId": id}
	asRow(t, request(f.api, "GET", base+"/requests/"+id+query, nil, f.cookie, ""), 404)
	first := programHTTPResponse(t, request(f.api, "POST", base+"/prepare", body, f.cookie, f.csrf))
	repeat := programHTTPResponse(t, request(f.api, "POST", base+"/prepare", body, f.cookie, f.csrf))
	if repeat.TicketID != first.TicketID {
		t.Fatal("same request created new interest")
	}
	v := awaitProgramHTTP(t, f, first, f.cookie)
	if v.Proxy.MIMEType != "video/mp4" || v.Proxy.Container != "mp4" || v.Proxy.VideoCodec != "h264" || v.Proxy.AudioCodec != "aac-lc" || v.Proxy.FrameCount != 25 || v.Proxy.DurationSamples != 48000 || v.Plan.PlanDigest != p.PlanDigest || v.Proxy.Width != p.Output.Width || v.Proxy.Height != p.Output.Height {
		t.Fatalf("wrong ready proof: %+v", v.Proxy)
	}
	file := request(f.api, "GET", v.Proxy.URL, nil, f.cookie, "")
	if file.Code != 200 || file.Header().Get("Content-Type") != "video/mp4" {
		t.Fatal(file.Code, file.Body.String())
	}
	digest := sha256.Sum256(file.Body.Bytes())
	if hex.EncodeToString(digest[:]) != v.Proxy.SHA256 || int64(file.Body.Len()) != v.Proxy.Size {
		t.Fatal("bytes do not match proof")
	}
	ranged := programRangeRequest(f, v.Proxy.URL, f.cookie, map[string]string{"Range": "bytes=0-19"})
	if ranged.Code != 206 || !bytes.Equal(ranged.Body.Bytes(), file.Body.Bytes()[:20]) {
		t.Fatal("actual Range differs", ranged.Code)
	}
	conditional := programRangeRequest(f, v.Proxy.URL, f.cookie, map[string]string{"If-None-Match": file.Header().Get("ETag")})
	if conditional.Code != 304 || conditional.Body.Len() != 0 {
		t.Fatal("conditional read", conditional.Code)
	}
	invalidRange := programRangeRequest(f, v.Proxy.URL, f.cookie, map[string]string{"Range": "bytes=999999999-"})
	if invalidRange.Code != 416 {
		t.Fatal("invalid range", invalidRange.Code)
	}
	for _, r := range []*httptest.ResponseRecorder{file, ranged, conditional, invalidRange} {
		if !strings.Contains(r.Header().Get("Cache-Control"), "no-store") {
			t.Fatal("media status lacks no-store", r.Code)
		}
	}
	// Verify actual bytes through FFmpeg, and compare to final same-plan audio
	// and frames. This is an isolated real render, not a mirrored DTO assertion.
	dir := t.TempDir()
	proxy := filepath.Join(dir, "preview.mp4")
	if e := os.WriteFile(proxy, file.Body.Bytes(), 0600); e != nil {
		t.Fatal(e)
	}
	final := filepath.Join(dir, "final.mp4")
	if _, e := media.RenderFromPlan(context.Background(), p, f.api.Media.Resolver(f.actor), final, f.api.Media.Compiler); e != nil {
		t.Fatal(e)
	}
	decode := func(file string, args ...string) []byte {
		t.Helper()
		argv := append([]string{"-v", "error", "-i", file}, args...)
		b, e := exec.Command("ffmpeg", argv...).Output()
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	if !bytes.Equal(decode(proxy, "-map", "0:a:0", "-f", "f32le", "pipe:1"), decode(final, "-map", "0:a:0", "-f", "f32le", "pipe:1")) {
		t.Fatal("actual decoded audio differs from final")
	}
	if !bytes.Equal(decode(proxy, "-map", "0:v:0", "-f", "framemd5", "pipe:1"), decode(final, "-map", "0:v:0", "-f", "framemd5", "pipe:1")) {
		t.Fatal("actual video frames differ from final")
	}
	// Program identity is inaccessible through old audio paths, and vice versa.
	audioBase := strings.Replace(base, "/program", "/audio", 1)
	asRow(t, request(f.api, "GET", audioBase+"/tickets/"+v.TicketID+query, nil, f.cookie, ""), 404)
	asRow(t, request(f.api, "GET", audioBase+"/requests/"+id+query, nil, f.cookie, ""), 404)
	audio := request(f.api, "POST", audioBase+"/prepare", body, f.cookie, f.csrf)
	if audio.Code != 200 && audio.Code != 202 {
		t.Fatal(audio.Code, audio.Body.String())
	}
	var old domain.AudioPreviewResponse
	if e := json.Unmarshal(audio.Body.Bytes(), &old); e != nil {
		t.Fatal(e)
	}
	if old.TicketID == v.TicketID {
		t.Fatal("audio/program share identity")
	}
	asRow(t, request(f.api, "GET", base+"/tickets/"+old.TicketID+query, nil, f.cookie, ""), 404)
	read := programHTTPResponse(t, request(f.api, "GET", base+"/requests/"+id+query, nil, f.cookie, ""))
	if read.TicketID != v.TicketID {
		t.Fatal("audio rewrote program request")
	}
	asRow(t, request(f.api, "DELETE", old.StatusURL, nil, f.cookie, f.csrf), 200)
	if !bytes.Equal(before, programHTTPState(t, f)) {
		t.Fatal("transient preview changed domain tables")
	}
	_, other, e := f.api.Media.Compile(context.Background(), f.actor, f.project.ID, f.project.BranchID, media.Options{Mode: "final", Width: 320, Height: 180})
	if e != nil {
		t.Fatal(e)
	}
	body["planDigest"] = other.PlanDigest
	asRow(t, request(f.api, "POST", base+"/prepare", body, f.cookie, f.csrf), 409)
	if _, e = f.store.Pool.Exec(context.Background(), "UPDATE projects SET revision=revision+1 WHERE id=$1", f.project.ID); e != nil {
		t.Fatal(e)
	}
	for _, path := range []string{v.StatusURL, v.Proxy.URL} {
		w := programRangeRequest(f, path, f.cookie, map[string]string{"Range": "bytes=0-19", "If-None-Match": file.Header().Get("ETag")})
		asRow(t, w, 409)
		if !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Fatal("stale cache header")
		}
	}
	asRow(t, request(f.api, "DELETE", base+"/requests/"+id+query, nil, f.cookie, f.csrf), 200)
}

func TestProgramPreviewHTTPViewerArchivedCancellationRevocationRestart(t *testing.T) {
	f := planHTTPFixture(t)
	// Read-only archive access remains read access; no edit lease is requested.
	if _, e := f.store.Pool.Exec(context.Background(), "UPDATE projects SET status='archived' WHERE id=$1", f.project.ID); e != nil {
		t.Fatal(e)
	}
	p := getPlanHTTP(t, f).Plan
	base := "/api/v1/projects/" + f.project.ID + "/render-preview/program"
	query := "?branchId=" + f.project.BranchID
	inv := asRow(t, request(f.api, "POST", "/api/v1/invitations", domain.Row{"role": "viewer", "expiresInHours": 1}, f.cookie, f.csrf), 201)
	accepted := request(f.api, "POST", "/api/v1/invitations/accept", domain.Row{"token": inv["token"], "name": "program-viewer", "password": "program-viewer-test-1234"}, nil, "")
	ss := asRow(t, accepted, 201)
	viewer := accepted.Result().Cookies()[0]
	csrf := domain.String(ss, "csrfToken")
	user := domain.String(domain.DecodeRow(ss["user"]), "id")
	body := domain.Row{"branchId": f.project.BranchID, "planDigest": p.PlanDigest, "requestId": domain.ID()}
	owner := programHTTPResponse(t, request(f.api, "POST", base+"/prepare", body, f.cookie, f.csrf))
	body["requestId"] = domain.ID()
	v := programHTTPResponse(t, request(f.api, "POST", base+"/prepare", body, viewer, csrf))
	if v.TicketID == owner.TicketID {
		t.Fatal("shared actor ticket")
	}
	asRow(t, request(f.api, "GET", owner.StatusURL, nil, viewer, ""), 404)
	asRow(t, request(f.api, "DELETE", owner.StatusURL, nil, viewer, csrf), 404)
	before := programHTTPState(t, f)
	asRow(t, request(f.api, "DELETE", owner.StatusURL, nil, f.cookie, f.csrf), 200)
	v = awaitProgramHTTP(t, f, v, viewer)
	if !bytes.Equal(before, programHTTPState(t, f)) {
		t.Fatal("viewer transient operations wrote domain")
	}
	asRow(t, request(f.api, "GET", strings.Replace(v.StatusURL, f.project.ID, domain.ID(), 1), nil, viewer, ""), 404)
	asRow(t, request(f.api, "GET", base+"/requests/"+v.RequestID+"?branchId="+domain.ID(), nil, viewer, ""), 404)
	if _, e := f.store.Pool.Exec(context.Background(), "UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2", f.actor.WorkspaceID, user); e != nil {
		t.Fatal(e)
	}
	for _, p := range []string{v.StatusURL, v.Proxy.URL} {
		w := programRangeRequest(f, p, viewer, map[string]string{"Range": "bytes=0-9", "If-None-Match": "\"" + v.Proxy.SHA256 + "\""})
		asRow(t, w, 401)
		if !strings.Contains(w.Header().Get("Cache-Control"), "no-store") || w.Header().Get("Content-Type") == "video/mp4" {
			t.Fatal("revoked bytes escaped")
		}
	}
	old := programHTTPResponse(t, request(f.api, "GET", base+"/requests/"+owner.RequestID+query, nil, f.cookie, ""))
	if old.Status != "cancelled" {
		t.Fatal("cancelled request resurrected")
	}
	restarted := New(f.store, f.api.Assets)
	defer restarted.Media.Close()
	asRow(t, request(restarted, "GET", owner.StatusURL, nil, f.cookie, ""), 404)
}

func TestProgramPreviewHTTPStrictQueriesUnauthenticatedAndCSRF(t *testing.T) {
	f := planHTTPFixture(t)
	before := programHTTPState(t, f)
	base := "/api/v1/projects/" + f.project.ID + "/render-preview/program"
	id := domain.ID()
	status := base + "/requests/" + id
	for _, q := range []string{"", "?branchId=bad", "?branchId=" + f.project.BranchID + "&branchId=" + f.project.BranchID, "?branchId=" + f.project.BranchID + "&other=1", "?branchId=%ZZ", "?branchId=%ff"} {
		asRow(t, request(f.api, "GET", status+q, nil, f.cookie, ""), 400)
	}
	for _, suffix := range []string{"/requests/" + id, "/tickets/" + id, "/tickets/" + id + "/file"} {
		w := request(f.api, "GET", base+suffix+"?branchId="+f.project.BranchID, nil, nil, "")
		asRow(t, w, 401)
		if !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Fatal("unauth response cached")
		}
	}
	body := domain.Row{"branchId": f.project.BranchID, "planDigest": strings.Repeat("a", 64), "requestId": id}
	asRow(t, request(f.api, "POST", base+"/prepare", body, f.cookie, ""), 403)
	asRow(t, request(f.api, "DELETE", status+"?branchId="+f.project.BranchID, nil, f.cookie, ""), 403)
	body["unexpected"] = "x"
	asRow(t, request(f.api, "POST", base+"/prepare", body, f.cookie, f.csrf), 400)
	if !bytes.Equal(before, programHTTPState(t, f)) {
		t.Fatal("rejected requests changed domain")
	}
}

func TestProgramPreviewHTTPIntegrityCheckedBeforeConditionalRead(t *testing.T) {
	f := planHTTPFixture(t)
	p := getPlanHTTP(t, f).Plan
	base := "/api/v1/projects/" + f.project.ID + "/render-preview/program"
	first := programHTTPResponse(t, request(f.api, "POST", base+"/prepare", domain.Row{"branchId": f.project.BranchID, "planDigest": p.PlanDigest, "requestId": domain.ID()}, f.cookie, f.csrf))
	v := awaitProgramHTTP(t, f, first, f.cookie)
	before := programHTTPState(t, f)
	// Deliberately corrupt only this test server's own transient derived file.
	// Keep its length, proving ETag/Range cannot replace an actual SHA check.
	handle, _, e := f.api.Media.Preview.FileProgram(context.Background(), f.actor, f.project.ID, f.project.BranchID, v.TicketID)
	if e != nil {
		t.Fatal(e)
	}
	file := handle.Name()
	if e = handle.Close(); e != nil {
		t.Fatal(e)
	}
	rel, e := filepath.Rel(f.api.Assets.Root, file)
	if e != nil || filepath.IsAbs(rel) || strings.HasPrefix(rel, "..") {
		t.Fatal("unexpected test cache path")
	}
	raw, e := os.ReadFile(file)
	if e != nil || len(raw) < 64 {
		t.Fatal(e)
	}
	raw[32] ^= 0x40
	if e = os.WriteFile(file, raw, 0600); e != nil {
		t.Fatal(e)
	}
	for _, headers := range []map[string]string{{"If-None-Match": "\"" + v.Proxy.SHA256 + "\""}, {"Range": "bytes=0-9"}} {
		w := programRangeRequest(f, v.Proxy.URL, f.cookie, headers)
		asRow(t, w, 503)
		if w.Header().Get("Content-Type") == "video/mp4" || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Fatal("invalid cached media bytes escaped")
		}
	}
	if !bytes.Equal(before, programHTTPState(t, f)) {
		t.Fatal("failed conditional read modified domain")
	}
}
