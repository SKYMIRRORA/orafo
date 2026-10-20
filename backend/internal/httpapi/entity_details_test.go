package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"orafo/internal/data"
	"orafo/internal/domain"
	"testing"
)

func TestEntityDetailsHTTPRealImageFixedTakeAndViewerReceipt(t *testing.T) {
	server, store := testAPI(t)
	ctx := context.Background()
	setup := request(server, "POST", "/api/v1/auth/setup", domain.Row{"name": "实体资料验收", "password": "local-test-password"}, nil, "")
	session := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := domain.String(session, "csrfToken")
	user := domain.String(domain.DecodeRow(session["user"]), "id")
	workspace := domain.String(domain.DecodeRow(session["workspace"]), "id")
	p := data.Principal{UserID: user, WorkspaceID: workspace, Role: "owner"}
	project := asRow(t, request(server, "POST", "/api/v1/projects", domain.Row{"name": "固定原件 HTTP 验收", "kind": "blank"}, cookie, csrf), 201)
	id, branch := domain.String(project, "id"), domain.String(project, "branchId")
	entity := domain.ID()
	base := "/api/v1/projects/" + id
	query := "?branchId=" + branch
	cmd := func(kind string, payload any, revs map[string]int64) domain.Command {
		b, _ := json.Marshal(payload)
		return domain.Command{CommandID: domain.ID(), Type: kind, SchemaVersion: 1, WorkspaceID: workspace, ProjectID: id, BranchID: branch, Actor: domain.Actor{Kind: "user", ID: user}, Scope: domain.Scope{EntityIDs: []string{entity}}, ExpectedRevisions: revs, Payload: b, CorrelationID: domain.ID()}
	}
	asRow(t, request(server, "POST", base+"/commands", cmd("entity.create", domain.Row{"id": entity, "type": "character", "title": "林夏"}, nil), cookie, csrf), 200)
	takes := []string{}
	for i := 0; i < 2; i++ {
		img := image.NewRGBA(image.Rect(0, 0, 32, 48))
		for y := 0; y < 48; y++ {
			for x := 0; x < 32; x++ {
				img.Set(x, y, color.RGBA{byte(30 + i*40), byte(x), byte(y), 255})
			}
		}
		var raw bytes.Buffer
		if e := png.Encode(&raw, img); e != nil {
			t.Fatal(e)
		}
		asset, e := server.Assets.PrepareArchive(ctx, p, "真实人物原件.png", data.Hash(raw.String()), int64(raw.Len()), bytes.NewReader(raw.Bytes()))
		if e != nil {
			t.Fatal(e)
		}
		aid, take := domain.ID(), domain.ID()
		takes = append(takes, take)
		if _, e = store.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key,width,height) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, aid, workspace, id, asset["name"], asset["mime_type"], asset["size"], asset["sha256"], asset["storage_key"], asset["width"], asset["height"]); e != nil {
			t.Fatal(e)
		}
		if _, e = store.Pool.Exec(ctx, `INSERT INTO takes(id,workspace_id,project_id,branch_id,entity_id,asset_id,label,status,selected) VALUES($1,$2,$3,$4,$5,$6,$7,'candidate',false)`, take, workspace, id, branch, entity, aid, "人物候选"); e != nil {
			t.Fatal(e)
		}
	}
	body := domain.DetailBody{SchemaVersion: 1, Name: "原始身份", Fields: map[string]domain.DetailValue{"distinctiveTraits": {Knowledge: "known", Value: "短黑发"}, "bodyDescription": {Knowledge: "unknown"}, "identityDescription": {Knowledge: "none"}}, SourceNature: "creative", SourceNote: "人工设定；原件为确定性 PNG 测试图，不冒充真实肖像", SourceTakeID: takes[0]}
	document := domain.ID()
	save := cmd("entityDetails.save", domain.Row{"id": document, "entityId": entity, "kind": "identity", "body": body}, nil)
	asRow(t, request(server, "POST", base+"/commands", save, cookie, csrf), 200)
	read := asRow(t, request(server, "GET", base+"/entity-details/"+entity+query, nil, cookie, ""), 200)
	documents := read["documents"].([]any)
	head := domain.DecodeRow(documents[0])
	version := domain.String(head, "draftVersionId")
	asRow(t, request(server, "POST", base+"/commands", cmd("entityDetails.confirm", domain.Row{"id": document, "versionId": version}, map[string]int64{document: int64(domain.Number(head, "revision"))}), cookie, csrf), 200)
	asRow(t, request(server, "POST", base+"/commands", cmd("take.select", domain.Row{"id": takes[1]}, map[string]int64{takes[1]: 1, entity: 1}), cookie, csrf), 200)
	after := asRow(t, request(server, "GET", base+"/entity-details/"+entity+query, nil, cookie, ""), 200)
	fixed := domain.DecodeRow(after["versions"].([]any)[0])
	if domain.String(domain.DecodeRow(fixed["body"]), "sourceTakeId") != takes[0] {
		t.Fatal("adoption silently redirected identity")
	}
	source := domain.DecodeRow(fixed["sourceSnapshot"])
	original := request(server, "GET", domain.String(source, "url"), nil, cookie, "")
	if original.Code != 200 {
		t.Fatal("fixed original unreadable", original.Code)
	}
	if _, e := png.Decode(bytes.NewReader(original.Body.Bytes())); e != nil {
		t.Fatal("original bytes not PNG", e)
	}
	if _, e := store.Pool.Exec(ctx, "UPDATE memberships SET role='viewer' WHERE user_id=$1", user); e != nil {
		t.Fatal(e)
	}
	receipt := asRow(t, request(server, "GET", base+"/entity-detail-commands/"+save.CommandID+query, nil, cookie, ""), 200)
	if receipt["commandId"] != save.CommandID || receipt["actorId"] != user {
		t.Fatal("receipt identity changed")
	}
	asRow(t, request(server, "GET", base+"/entity-detail-commands/"+domain.ID()+query, nil, cookie, ""), 404)
	asRow(t, request(server, "POST", base+"/commands", cmd("entityDetails.save", domain.Row{"id": document, "entityId": entity, "kind": "identity", "body": body}, map[string]int64{document: 3}), cookie, csrf), 403)
	asRow(t, request(server, "GET", base+"/entity-details/"+entity+"?branchId="+domain.ID(), nil, cookie, ""), 404)
}
