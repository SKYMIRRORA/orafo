package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/uploads"
)

func TestScriptFileHTTPOriginalBytesNewIdentityCASAndExport(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "文稿文件验收", "password": "local-test-password"}, nil, "")
	session := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := domain.String(session, "csrfToken")
	p := data.Principal{UserID: domain.String(domain.DecodeRow(session["user"]), "id"), WorkspaceID: domain.String(domain.DecodeRow(session["workspace"]), "id"), Role: "owner"}
	project := asRow(t, request(api, "POST", "/api/v1/projects", domain.Row{"name": "文件独立夹具", "kind": "blank"}, cookie, csrf), 201)
	pid, branch := domain.String(project, "id"), domain.String(project, "branchId")
	base := "/api/v1/projects/" + pid
	command := func(kind string, payload domain.Row, revs map[string]int64, entity string) domain.Command {
		raw, _ := json.Marshal(payload)
		return domain.Command{CommandID: domain.ID(), Type: kind, SchemaVersion: 1, WorkspaceID: p.WorkspaceID, ProjectID: pid, BranchID: branch, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: []string{entity}}, ExpectedRevisions: revs, Payload: raw, CorrelationID: domain.ID()}
	}
	source := append([]byte{0xef, 0xbb, 0xbf}, []byte(".EXT. 河岸 - 清晨 #2A#\r\n\r\n!钥匙 *保留*\r\n\r\n@阿岚\r\n(轻声)\r\n🙂天亮前回来。\r\n")...)
	name := "河岸.fountain"
	script, entity := domain.ID(), domain.ID()
	req := httptest.NewRequest(http.MethodPost, base+"/scripts/file-preview?name="+url.QueryEscape(name)+"&scriptId="+script, bytes.NewReader(source))
	req.AddCookie(cookie)
	req.Header.Set("X-CSRF-Token", csrf)
	preview := httptest.NewRecorder()
	api.ServeHTTP(preview, req)
	v := asRow(t, preview, 200)
	if domain.String(domain.DecodeRow(v["source"]), "sha256") != domain.ScriptHash(string(source)) {
		t.Fatal("preview did not retain bytes")
	}
	u := uploads.Input{ID: domain.ID(), ProjectID: pid, BranchID: branch, Name: name, Kind: "text", MIME: "text/plain", Size: int64(len(source)), SHA256: domain.ScriptHash(string(source))}
	if _, e := api.Uploads.Create(ctx, p, u); e != nil {
		t.Fatal(e)
	}
	if _, e := api.Uploads.Put(ctx, p, u.ID, 0, u.SHA256, bytes.NewReader(source)); e != nil {
		t.Fatal(e)
	}
	completed, e := api.Uploads.Complete(ctx, p, u.ID)
	if e != nil {
		t.Fatal(e)
	}
	c := command("script.import", domain.Row{"id": script, "entityId": entity, "sourceAssetId": completed.Result.Asset.ID, "sourceSha256": u.SHA256, "mode": "new", "title": "河岸导入稿", "confirmed": true}, map[string]int64{entity: 0}, entity)
	if r := request(api, "POST", base+"/commands", c, cookie, csrf); r.Code < 400 {
		t.Fatal("generic import bypass accepted")
	}
	asRow(t, request(api, "POST", base+"/scripts/import", c, cookie, csrf), 200)
	replay := asRow(t, request(api, "POST", base+"/scripts/import", c, cookie, csrf), 200)
	if replay["replayed"] != true {
		t.Fatal("import duplicated")
	}
	snap, e := store.Snapshot(ctx, p, pid)
	if e != nil || len(snap.Scripts) != 1 || len(snap.Clips) != 0 {
		t.Fatal("import side effects", e)
	}
	for _, take := range snap.Takes {
		if take["selected"] == true {
			t.Fatal("implicit adoption")
		}
	}
	original := domain.DecodeRow(snap.Scripts[0]["originalDocument"])
	if domain.String(original, "content") != string(source[3:]) {
		t.Fatal("CRLF original changed")
	}
	download := base + "/scripts/" + script + "/export?branchId=" + branch + "&revision=1&format="
	raw := request(api, "GET", download+"original", nil, cookie, "")
	if raw.Code != 200 || !bytes.Equal(raw.Body.Bytes(), source) {
		t.Fatal("byte-identical original lost", raw.Code)
	}
	if request(api, "GET", download+"original", nil, nil, "").Code != 401 {
		t.Fatal("unauthenticated original")
	}
	formatted := asRow(t, request(api, "GET", download+"fountain", nil, cookie, ""), 200)
	if formatted["canExport"] != true {
		t.Fatalf("%+v", formatted)
	}
	if _, e = domain.DecodeScriptFile([]byte(domain.String(formatted, "text")), "roundtrip.fountain", domain.ID()); e != nil {
		t.Fatal(e)
	}
	if _, e = data.ValidateArchiveGraph(snap); e != nil {
		t.Fatal(e)
	}
	assetRow, e := store.Asset(ctx, p, completed.Result.Asset.ID)
	if e != nil {
		t.Fatal(e)
	}
	copyProject, e := store.ImportProject(ctx, p, domain.ID(), data.Hash("script-file-copy"), "文稿原件移植", snap, map[string]domain.Row{completed.Result.Asset.ID: assetRow}, nil)
	if e != nil {
		t.Fatal(e)
	}
	copySnap, e := store.Snapshot(ctx, p, copyProject.Project.ID)
	if e != nil {
		t.Fatal(e)
	}
	copySource := domain.DecodeRow(domain.DecodeRow(copySnap.Scripts[0]["originalDocument"])["source"])
	if copySource["assetId"] == completed.Result.Asset.ID || copySource["sha256"] != u.SHA256 {
		t.Fatal("archive source identity not remapped")
	}
	if _, e = data.ValidateArchiveGraph(copySnap); e != nil {
		t.Fatal(e)
	}
	copyURL := "/api/v1/projects/" + copyProject.Project.ID + "/scripts/" + domain.String(copySnap.Scripts[0], "id") + "/export?branchId=" + copyProject.Project.BranchID + "&revision=1&format=original"
	if r := request(api, "GET", copyURL, nil, cookie, ""); r.Code != 200 || !bytes.Equal(r.Body.Bytes(), source) {
		t.Fatal("imported source original unavailable", r.Code, r.Body.String())
	}
	// Current nonempty/structured script can never be a replacement target.
	overwrite := command("script.import", domain.Row{"id": domain.ID(), "entityId": entity, "sourceAssetId": completed.Result.Asset.ID, "sourceSha256": u.SHA256, "mode": "initialize", "confirmed": true}, map[string]int64{entity: 1}, entity)
	if request(api, "POST", base+"/scripts/import", overwrite, cookie, csrf).Code < 400 {
		t.Fatal("existing script overwritten")
	}
	// A true empty target is checked with its frozen CAS, and stale intent cannot overwrite edits.
	empty := domain.ID()
	asRow(t, request(api, "POST", base+"/commands", command("entity.create", domain.Row{"id": empty, "type": "script", "title": "空稿"}, nil, empty), cookie, csrf), 200)
	init := command("script.import", domain.Row{"id": domain.ID(), "entityId": empty, "sourceAssetId": completed.Result.Asset.ID, "sourceSha256": u.SHA256, "mode": "initialize", "confirmed": true}, map[string]int64{empty: 1}, empty)
	asRow(t, request(api, "POST", base+"/commands", command("entity.update", domain.Row{"id": empty, "content": "另一窗口正文"}, map[string]int64{empty: 1}, empty), cookie, csrf), 200)
	if request(api, "POST", base+"/scripts/import", init, cookie, csrf).Code != 409 {
		t.Fatal("stale empty target accepted")
	}
	// Actual stored-file corruption blocks original download and new import; committed replay remains known.
	file, e := api.Assets.Resolve(ctx, p, completed.Result.Asset.ID)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(file, []byte("broken"), 0600); e != nil {
		t.Fatal(e)
	}
	if request(api, "GET", download+"original", nil, cookie, "").Code < 400 {
		t.Fatal("corrupt original downloaded")
	}
	asRow(t, request(api, "POST", base+"/scripts/import", c, cookie, csrf), 200)
}
