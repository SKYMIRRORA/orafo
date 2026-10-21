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
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func TestCreationHTTPRealMediaShareRightsRangeArchiveAndRevocation(t *testing.T) {
	s, store := testAPI(t)
	ctx := context.Background()
	setup := request(s, "POST", "/api/v1/auth/setup", domain.Row{"name": "过程分享验收", "password": "creation-process-test-only"}, nil, "")
	session := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := domain.String(session, "csrfToken")
	uid := domain.String(domain.DecodeRow(session["user"]), "id")
	wid := domain.String(domain.DecodeRow(session["workspace"]), "id")
	p := data.Principal{UserID: uid, WorkspaceID: wid, Role: "owner"}
	project := asRow(t, request(s, "POST", "/api/v1/projects", domain.Row{"name": "固定创作作品", "kind": "blank"}, cookie, csrf), 201)
	id, branch := domain.String(project, "id"), domain.String(project, "branchId")
	base := "/api/v1/projects/" + id
	command := func(kind string, payload domain.Row, expected map[string]int64) domain.Command {
		raw, _ := json.Marshal(payload)
		return domain.Command{CommandID: domain.ID(), Type: kind, SchemaVersion: 1, WorkspaceID: wid, ProjectID: id, BranchID: branch, Actor: domain.Actor{Kind: "user", ID: uid}, Scope: domain.Scope{}, ExpectedRevisions: expected, Payload: raw, CorrelationID: domain.ID()}
	}
	legacy, _ := json.Marshal(domain.Row{"format": "orafo-script-v1", "text": "公开版不暴露这段私有工程正文", "messages": []domain.Row{{"role": "user", "text": "SECRET-CHAT"}}, "scriptStudio": domain.Row{"pendingInstruction": "SECRET-AUTOLAUNCH", "paintFirst": true, "nodeSessions": domain.Row{"x": domain.Row{"messages": []domain.Row{{"text": "SECRET-SESSION"}}}}}})
	asRow(t, request(s, "POST", base+"/commands", command("entity.create", domain.Row{"id": domain.ID(), "type": "script", "title": "正文", "content": string(legacy)}, nil), cookie, csrf), 200)
	img := image.NewRGBA(image.Rect(0, 0, 48, 32))
	img.Set(8, 8, color.RGBA{R: 100, G: 240, B: 170, A: 255})
	var content bytes.Buffer
	if e := png.Encode(&content, img); e != nil {
		t.Fatal(e)
	}
	prepared, e := s.Assets.PrepareArchive(ctx, p, "SECRET-FILE-NAME.png", data.Hash(content.String()), int64(content.Len()), bytes.NewReader(content.Bytes()))
	if e != nil {
		t.Fatal(e)
	}
	aid := domain.ID()
	if _, e = store.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key,width,height)VALUES($1,$2,$3,$4,$5,$6,$7,$8,48,32)`, aid, wid, id, prepared["name"], prepared["mime_type"], prepared["size"], prepared["sha256"], prepared["storage_key"]); e != nil {
		t.Fatal(e)
	}
	snap, e := store.Snapshot(ctx, p, id)
	if e != nil {
		t.Fatal(e)
	}
	save := domain.Row{"operationId": domain.ID(), "name": "交付前", "branchId": branch, "expectedRevision": snap.Project.Revision}
	asRow(t, request(s, "POST", base+"/creation-versions", save, cookie, ""), 403)
	fixed := asRow(t, request(s, "POST", base+"/creation-versions", save, cookie, csrf), 201)
	vid := domain.String(fixed, "id")
	if fixed["projectRevision"] != float64(snap.Project.Revision) {
		t.Fatal("not exact saved revision", fixed)
	}
	asRow(t, request(s, "POST", base+"/creation-versions", save, cookie, csrf), 200)
	badSave := domain.Row{"operationId": save["operationId"], "name": "改名复用", "branchId": branch, "expectedRevision": snap.Project.Revision}
	asRow(t, request(s, "POST", base+"/creation-versions", badSave, cookie, csrf), 409)
	asRow(t, request(s, "GET", base+"/creation-versions/"+vid, nil, cookie, ""), 200)
	shareInput := domain.Row{"operationId": domain.ID(), "versionId": vid, "mode": "process", "assetIds": []string{aid}, "expiresAt": time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano)}
	blocked := asRow(t, request(s, "POST", base+"/creation-shares/prepare", shareInput, cookie, csrf), 409)
	if !strings.Contains(domain.String(blocked, "message"), "公开分发条件") {
		t.Fatal(blocked)
	}
	// Rights are registered through the actual existing command route, never by
	// clearing an unknown flag directly in SQL.
	rights := domain.UnknownAssetUseValues()
	rights.SourceName = "本次隔离验收创建的PNG"
	rights.Creator = "隔离验收"
	rights.SourceNotes = "由本测试创建的合成图，仅验证真实字节与分享机制"
	rights.Purposes = domain.AssetUsePurposes{Mode: "only", Values: []string{"public_distribution"}}
	rights.CommercialUse = "allowed"
	rights.OriginalDistribution = "allowed"
	rights.Expiry = domain.AssetUseExpiry{Mode: "none"}
	saveRights := func(values domain.AssetUseValues) {
		record, e := store.AssetUseRecord(ctx, p, id, branch, aid)
		if e != nil {
			t.Fatal(e)
		}
		c := command("assetUse.save", domain.Row{"assetId": aid, "values": values, "reason": "隔离测试原件明确登记", "confirmImported": false}, map[string]int64{record.ID: record.Revision})
		c.Scope.AssetIDs = []string{aid}
		asRow(t, request(s, "POST", base+"/assets/"+aid+"/use-record/commands", c, cookie, csrf), 200)
	}
	saveRights(rights)
	share := asRow(t, request(s, "POST", base+"/creation-shares/prepare", shareInput, cookie, csrf), 201)
	sid := domain.String(share, "id")
	digest := domain.String(share, "digest")
	if share["url"] != nil {
		t.Fatal("prepared share publicly addressable")
	}
	manifestRaw, _ := json.Marshal(share["manifest"])
	if bytes.Contains(manifestRaw, []byte("SECRET-")) || bytes.Contains(manifestRaw, []byte("公开版不暴露")) {
		t.Fatal("public projection leaked body", string(manifestRaw))
	}
	asRow(t, request(s, "POST", base+"/creation-shares/"+sid+"/publish", domain.Row{"operationId": domain.ID(), "digest": "wrong"}, cookie, csrf), 409)
	publish := domain.Row{"operationId": domain.ID(), "digest": digest}
	published := asRow(t, request(s, "POST", base+"/creation-shares/"+sid+"/publish", publish, cookie, csrf), 200)
	url := domain.String(published, "url")
	if !strings.HasPrefix(url, "/api/v1/creation-shares/") {
		t.Fatal(url)
	}
	asRow(t, request(s, "POST", base+"/creation-shares/"+sid+"/publish", publish, cookie, csrf), 200)
	html := request(s, "GET", url, nil, nil, "")
	if html.Code != 200 || !strings.Contains(html.Body.String(), "<img") || !strings.Contains(html.Body.String(), "已保存") || strings.Contains(html.Body.String(), "SECRET-") || !strings.Contains(html.Header().Get("Cache-Control"), "no-store") {
		t.Fatal(html.Code, html.Body.String())
	}
	asRow(t, request(s, "GET", url+"/manifest", nil, nil, ""), 200)
	rangeRequest := httptest.NewRequest("GET", url+"/assets/"+aid, nil)
	rangeRequest.Header.Set("Range", "bytes=0-15")
	rw := httptest.NewRecorder()
	s.ServeHTTP(rw, rangeRequest)
	if rw.Code != http.StatusPartialContent || !bytes.Equal(rw.Body.Bytes(), content.Bytes()[:16]) {
		t.Fatal("real media Range", rw.Code, rw.Body.String())
	}
	asRow(t, request(s, "GET", url+"/assets/"+domain.ID(), nil, nil, ""), 404)
	archive := request(s, "GET", base+"/creation-versions/"+vid+"/archive", nil, cookie, "")
	if archive.Code != 200 {
		t.Fatal(archive.Code, archive.Body.String())
	}
	az, e := zip.NewReader(bytes.NewReader(archive.Body.Bytes()), int64(archive.Body.Len()))
	if e != nil {
		t.Fatal(e)
	}
	authoringFound := false
	for _, f := range az.File {
		if f.Name == "project.orafo.json" {
			r, _ := f.Open()
			body, _ := io.ReadAll(r)
			r.Close()
			if bytes.Contains(body, []byte("SECRET-CHAT")) || bytes.Contains(body, []byte("SECRET-AUTOLAUNCH")) || bytes.Contains(body, []byte("paintFirst")) {
				t.Fatal("private archive retained legacy chats or auto launch")
			}
			authoringFound = bytes.Contains(body, []byte("公开版不暴露这段私有工程正文"))
		}
	}
	if !authoringFound {
		t.Fatal("editable frozen authoring graph missing")
	}
	zipResponse := request(s, "GET", base+"/creation-shares/"+sid+"/package", nil, cookie, "")
	if zipResponse.Code != 200 {
		t.Fatal(zipResponse.Code, zipResponse.Body.String())
	}
	zr, e := zip.NewReader(bytes.NewReader(zipResponse.Body.Bytes()), int64(zipResponse.Body.Len()))
	if e != nil {
		t.Fatal(e)
	}
	foundMedia, foundHTML, foundOmissions := false, false, false
	for _, f := range zr.File {
		r, _ := f.Open()
		body, _ := io.ReadAll(r)
		r.Close()
		if strings.HasPrefix(f.Name, "media/") {
			foundMedia = bytes.Equal(body, content.Bytes())
		} else {
			if bytes.Contains(body, []byte("SECRET-")) || bytes.Contains(body, []byte("公开版不暴露")) || bytes.Contains(body, []byte("/api/v1/assets/")) {
				t.Fatal("offline public package leaked private source", f.Name)
			}
			if f.Name == "index.html" {
				foundHTML = bytes.Contains(body, []byte("src=\"media/"))
			}
			if f.Name == "omissions.json" {
				foundOmissions = true
			}
		}
	}
	if !foundMedia || !foundHTML || !foundOmissions {
		t.Fatal("not a portable real-media share package")
	}
	// Replacing bytes cannot inherit the frozen grant, even with the same URL.
	disk, e := s.Assets.Resolve(ctx, p, aid)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(disk, []byte("changed-media"), 0600); e != nil {
		t.Fatal(e)
	}
	corrupt := request(s, "GET", url+"/assets/"+aid, nil, nil, "")
	if corrupt.Code != 409 {
		t.Fatal("corrupt media served", corrupt.Code)
	}
	asRow(t, request(s, "POST", base+"/creation-versions/"+vid+"/copy", domain.Row{"operationId": domain.ID(), "name": "不得复制损坏原件"}, cookie, csrf), 409)
	if e = os.WriteFile(disk, content.Bytes(), 0600); e != nil {
		t.Fatal(e)
	}
	copyResponse := asRow(t, request(s, "POST", base+"/creation-versions/"+vid+"/copy", domain.Row{"operationId": domain.ID(), "name": "旧版另开方案"}, cookie, csrf), 201)
	copyProject := domain.String(domain.DecodeRow(copyResponse["project"]), "id")
	if copyProject == "" || copyProject == id {
		t.Fatal(copyResponse)
	}
	var copiedRuns int
	if e = store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs WHERE project_id=$1`, copyProject).Scan(&copiedRuns); e != nil || copiedRuns != 0 {
		t.Fatal("copied project started execution", e)
	}
	rights.OriginalDistribution = "forbidden"
	saveRights(rights)
	invalid := request(s, "GET", url, nil, nil, "")
	if invalid.Code != 404 || !strings.Contains(invalid.Body.String(), "此分享已失效或无权访问") || strings.Contains(invalid.Body.String(), "requestId") {
		t.Fatal(invalid.Code, invalid.Body.String())
	}
	asRow(t, request(s, "GET", url+"/assets/"+aid, nil, nil, ""), 404)
	asRow(t, request(s, "GET", base+"/creation-shares/"+sid+"/package", nil, cookie, ""), 409)
	asRow(t, request(s, "POST", base+"/creation-shares/"+sid+"/revoke", domain.Row{"operationId": domain.ID()}, cookie, csrf), 200)
	// Changing policy back does not silently refresh the old reviewed grant.
	rights.OriginalDistribution = "allowed"
	saveRights(rights)
	asRow(t, request(s, "GET", url+"/manifest", nil, nil, ""), 404)
	shareInput["operationId"] = domain.ID()
	renewed := asRow(t, request(s, "POST", base+"/creation-shares/prepare", shareInput, cookie, csrf), 201)
	rid := domain.String(renewed, "id")
	renewPublish := domain.Row{"operationId": domain.ID(), "digest": renewed["digest"]}
	renewed = asRow(t, request(s, "POST", base+"/creation-shares/"+rid+"/publish", renewPublish, cookie, csrf), 200)
	renewURL := domain.String(renewed, "url")
	if _, e = store.Pool.Exec(ctx, `UPDATE creation_shares SET expires_at=now()-interval '1 second' WHERE id=$1`, rid); e != nil {
		t.Fatal(e)
	}
	expired := request(s, "GET", renewURL, nil, nil, "")
	if expired.Code != 404 {
		t.Fatal("expired link remained public", expired.Code)
	}
	if _, e = store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, wid, uid); e != nil {
		t.Fatal(e)
	}
	asRow(t, request(s, "POST", base+"/creation-versions", domain.Row{"operationId": domain.ID(), "name": "无写权", "expectedRevision": snap.Project.Revision}, cookie, csrf), 403)
}
