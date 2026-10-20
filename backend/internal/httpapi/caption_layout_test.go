package httpapi

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"strconv"
	"testing"
)

func TestCaptionLayoutHTTPPurePreviewCASReceiptAndSourceReview(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "字幕样式验收", "password": "local-test-password"}, nil, "")
	ss := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := domain.String(ss, "csrfToken")
	uid := domain.String(domain.DecodeRow(ss["user"]), "id")
	wid := domain.String(domain.DecodeRow(ss["workspace"]), "id")
	pr := asRow(t, request(api, "POST", "/api/v1/projects", domain.Row{"name": "字幕排版隔离测试", "kind": "blank"}, cookie, csrf), 201)
	pid, bid := domain.String(pr, "id"), domain.String(pr, "branchId")
	base := "/api/v1/projects/" + pid
	id := domain.ID()
	style := domain.DefaultCaptionStyle()
	payload := domain.Row{"id": id, "text": "保留标点，\n人工换行。", "startTick": 1000, "endTick": 4000, "timebase": 1000, "style": style}
	command := func(rev int64) domain.Command {
		b, _ := json.Marshal(payload)
		return domain.Command{CommandID: domain.ID(), Type: "caption.upsert", SchemaVersion: 1, WorkspaceID: wid, ProjectID: pid, BranchID: bid, Actor: domain.Actor{Kind: "user", ID: uid}, Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{id: rev}, Payload: b, CorrelationID: domain.ID()}
	}
	c := command(0)
	body := httpLeaseCommand(t, api, cookie, csrf, c)
	asRow(t, request(api, "POST", base+"/commands", body, cookie, csrf), 200)
	archive := request(api, "GET", base+"/export?format=zip&branchId="+bid, nil, cookie, "")
	if archive.Code != 200 {
		t.Fatal("caption project export", archive.Code, archive.Body.String())
	}
	imported := asRow(t, importRequest(api, archive.Body.Bytes(), "字幕样式独立导入", domain.ID(), cookie, csrf), 201)
	newProject := domain.String(domain.DecodeRow(imported["project"]), "id")
	newSnap := asRow(t, request(api, "GET", "/api/v1/projects/"+newProject, nil, cookie, ""), 200)
	importCaptions, _ := newSnap["captions"].([]any)
	if len(importCaptions) != 1 {
		t.Fatal("caption missing from imported project")
	}
	importCaption := domain.DecodeRow(importCaptions[0])
	importStyle, e := domain.CaptionStyleFrom(importCaption["style"])
	if e != nil || importStyle == nil || *importStyle != style || domain.String(importCaption, "id") == id || importCaption["text"] != payload["text"] {
		t.Fatal("style/text not portable under new identity", e, importCaption)
	}
	caps := asRow(t, request(api, "GET", base+"/captions/capabilities", nil, cookie, ""), 200)
	if caps["maxCharacters"] != float64(2000) {
		t.Fatal(caps)
	}
	var before, after int
	count := `SELECT (SELECT count(*) FROM commands WHERE project_id=$1)+(SELECT count(*) FROM assets WHERE project_id=$1)+(SELECT count(*) FROM takes WHERE project_id=$1)`
	if e := store.Pool.QueryRow(ctx, count, pid).Scan(&before); e != nil {
		t.Fatal(e)
	}
	input := domain.Row{"text": payload["text"], "startTick": 1000, "endTick": 4000, "style": style, "width": 1280, "height": 720}
	preview := asRow(t, request(api, "POST", base+"/captions/layout-preview", input, cookie, csrf), 200)
	if preview["canRender"] != true || domain.String(preview, "fontSha256") == "" {
		t.Fatal("actual pinned preview missing")
	}
	if e := store.Pool.QueryRow(ctx, count, pid).Scan(&after); e != nil || before != after {
		t.Fatal("preview wrote project records", e)
	}
	// Anchor is a fixture for preservation; a generic style command cannot forge it.
	anchor := domain.Row{"needsReview": true, "transcriptId": domain.ID(), "transcriptRevision": 3, "usageId": domain.ID(), "manualNote": "do not clear"}
	raw, _ := json.Marshal(anchor)
	if _, e := store.Pool.Exec(ctx, `UPDATE captions SET source_anchor=$1 WHERE id=$2`, raw, id); e != nil {
		t.Fatal(e)
	}
	style.Fill = "#FFE099"
	payload["style"] = style
	c = command(1)
	body = httpLeaseCommand(t, api, cookie, csrf, c)
	asRow(t, request(api, "POST", base+"/commands", body, cookie, csrf), 200)
	var saved []byte
	var rev int64
	if e := store.Pool.QueryRow(ctx, `SELECT source_anchor,revision FROM captions WHERE id=$1`, id).Scan(&saved, &rev); e != nil {
		t.Fatal(e)
	}
	var got domain.Row
	json.Unmarshal(saved, &got)
	if got["needsReview"] != true || got["manualNote"] != "do not clear" {
		t.Fatal("style changed source anchor", got)
	}
	if v := asRow(t, request(api, "POST", base+"/commands", body, cookie, csrf), 200); v["replayed"] != true {
		t.Fatal("same command duplicated")
	}
	stale := command(1)
	asRow(t, request(api, "POST", base+"/commands", stale, cookie, csrf), 409)
	anchor["needsReview"] = false
	raw, _ = json.Marshal(anchor)
	if _, e := store.Pool.Exec(ctx, `UPDATE captions SET source_anchor=$1 WHERE id=$2`, raw, id); e != nil {
		t.Fatal(e)
	}
	payload["endTick"] = 4200
	c = command(rev)
	body = httpLeaseCommand(t, api, cookie, csrf, c)
	asRow(t, request(api, "POST", base+"/commands", body, cookie, csrf), 200)
	if e := store.Pool.QueryRow(ctx, `SELECT source_anchor,revision FROM captions WHERE id=$1`, id).Scan(&saved, &rev); e != nil {
		t.Fatal(e)
	}
	json.Unmarshal(saved, &got)
	if got["needsReview"] != true || got["transcriptId"] != anchor["transcriptId"] {
		t.Fatal("manual timing lost source review", got)
	}
	url := base + "/captions/" + id + "/layout-preview?branchId=" + bid + "&width=720&height=1280&revision=" + strconv.FormatInt(rev, 10)
	asRow(t, request(api, "GET", url, nil, cookie, ""), 200)
	asRow(t, request(api, "GET", url+"0", nil, cookie, ""), 409)
	if _, e := store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, wid, uid); e != nil {
		t.Fatal(e)
	}
	asRow(t, request(api, "GET", url, nil, cookie, ""), 200)
	asRow(t, request(api, "POST", base+"/captions/layout-preview", input, cookie, csrf), 403)
	asRow(t, request(api, "POST", base+"/commands", body, cookie, csrf), 403)
	r := asRow(t, request(api, "GET", base+"/captions/commands/"+c.CommandID+"?branchId="+bid, nil, cookie, ""), 200)
	if r["commandId"] != c.CommandID {
		t.Fatal(r)
	}
	asRow(t, request(api, "GET", base+"/captions/commands/"+domain.ID()+"?branchId="+bid, nil, cookie, ""), 404)
	asRow(t, request(api, "GET", base+"/captions/commands/"+c.CommandID+"?branchId="+domain.ID(), nil, cookie, ""), 404)
	t.Log("real PostgreSQL: pinned preview creates zero Asset/Take/command; exact replay, CAS409, source anchor retention, viewer GET200 and POST403")
}
