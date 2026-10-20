package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"mime/multipart"
	"net/http/httptest"
	"orafo/internal/domain"
	"testing"
)

func TestAssetOrganizationHTTPImmutableOriginalCSRFReceiptAndUndo(t *testing.T) {
	server, store := testAPI(t)
	setup := request(server, "POST", "/api/v1/auth/setup", domain.Row{"name": "素材整理验收", "password": "local-test-password"}, nil, "")
	session := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := domain.String(session, "csrfToken")
	user := domain.String(domain.DecodeRow(session["user"]), "id")
	workspace := domain.String(domain.DecodeRow(session["workspace"]), "id")
	project := asRow(t, request(server, "POST", "/api/v1/projects", domain.Row{"name": "素材资料真实HTTP", "kind": "blank"}, cookie, csrf), 201)
	projectID, branch := domain.String(project, "id"), domain.String(project, "branchId")
	base := "/api/v1/projects/" + projectID
	var original bytes.Buffer
	if e := png.Encode(&original, image.NewRGBA(image.Rect(0, 0, 16, 12))); e != nil {
		t.Fatal(e)
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, e := form.CreateFormFile("file", "原文件.png")
	if e != nil {
		t.Fatal(e)
	}
	part.Write(original.Bytes())
	form.WriteField("branchId", branch)
	form.Close()
	req := httptest.NewRequest("POST", base+"/assets", &body)
	req.AddCookie(cookie)
	req.Header.Set("X-CSRF-Token", csrf)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("Idempotency-Key", domain.ID())
	w := httptest.NewRecorder()
	server.ServeHTTP(w, req)
	uploaded := asRow(t, w, 201)
	asset := domain.DecodeRow(uploaded["asset"])
	assetID := domain.String(asset, "id")
	listing := asRow(t, request(server, "GET", base+"/asset-metadata", nil, cookie, ""), 200)
	if len(listing["items"].([]any)) != 1 {
		t.Fatal("upload did not initialize metadata")
	}
	metadata := domain.DecodeRow(listing["items"].([]any)[0])
	if metadata["displayName"] != "原文件.png" || metadata["assetId"] != assetID {
		t.Fatal("mutable baseline lost original identity")
	}
	rules := domain.AssetOrganizationRules{Name: domain.AssetNameRule{Mode: "prefix", Text: "参考 · ", Start: 1, Digits: 3}, Tags: domain.AssetTagsRule{Mode: "add", Values: []string{"光线"}}, Purpose: domain.AssetPurposeRule{Mode: "set", Value: "镜头参考"}, Collection: domain.AssetCollectionRule{Mode: "keep"}}
	input := domain.AssetOrganizationInput{BranchID: branch, AssetIDs: []string{assetID}, Rules: rules}
	asRow(t, request(server, "POST", base+"/asset-organization/preview", input, cookie, ""), 403)
	previewResponse := request(server, "POST", base+"/asset-organization/preview", input, cookie, csrf)
	asRow(t, previewResponse, 200)
	var preview domain.AssetOrganizationPreview
	if e = json.Unmarshal(previewResponse.Body.Bytes(), &preview); e != nil {
		t.Fatal(e)
	}
	envelope := func(kind string, payload domain.Row, revs map[string]int64) domain.Command {
		b, _ := json.Marshal(payload)
		return domain.Command{CommandID: domain.ID(), Type: kind, SchemaVersion: 1, WorkspaceID: workspace, ProjectID: projectID, BranchID: branch, Actor: domain.Actor{Kind: "user", ID: user}, Scope: domain.Scope{EntityIDs: []string{}, AssetIDs: []string{assetID}}, ExpectedRevisions: revs, Payload: b, CorrelationID: domain.ID()}
	}
	cmd := envelope("assetMetadata.organize", domain.Row{"assetIds": input.AssetIDs, "rules": rules, "digest": preview.Digest}, preview.ExpectedRevisions)
	asRow(t, request(server, "POST", base+"/commands", cmd, cookie, csrf), 200)
	receipt := asRow(t, request(server, "GET", base+"/asset-organization/commands/"+cmd.CommandID, nil, cookie, ""), 200)
	if receipt["commandId"] != cmd.CommandID || receipt["actorId"] != user {
		t.Fatal("receipt actor/identity changed")
	}
	asRow(t, request(server, "GET", base+"/asset-organization/commands/"+domain.ID(), nil, cookie, ""), 404)
	history := asRow(t, request(server, "GET", base+"/asset-organization/batches", nil, cookie, ""), 200)
	if len(history["items"].([]any)) != 1 {
		t.Fatal("durable history absent")
	}
	download := request(server, "GET", "/api/v1/assets/"+assetID+"/file", nil, cookie, "")
	if download.Code != 200 || !bytes.Equal(download.Body.Bytes(), original.Bytes()) {
		t.Fatal("metadata changed original bytes")
	}
	current := asRow(t, request(server, "GET", base+"/asset-metadata", nil, cookie, ""), 200)
	if domain.DecodeRow(current["items"].([]any)[0])["displayName"] != "参考 · 原文件.png" {
		t.Fatal("submitted metadata not readable")
	}
	undoResponse := request(server, "POST", base+"/asset-organization/batches/"+cmd.CommandID+"/undo-preview", domain.Row{"branchId": branch}, cookie, csrf)
	asRow(t, undoResponse, 200)
	var undo domain.AssetOrganizationUndoPreview
	if e = json.Unmarshal(undoResponse.Body.Bytes(), &undo); e != nil || !undo.CanUndo {
		t.Fatal("undo preview failed", e)
	}
	asRow(t, request(server, "POST", base+"/commands", envelope("assetMetadata.undo", domain.Row{"batchCommandId": cmd.CommandID, "digest": undo.Digest}, undo.ExpectedRevisions), cookie, csrf), 200)
	if _, e = store.Pool.Exec(context.Background(), "UPDATE memberships SET role='viewer' WHERE user_id=$1", user); e != nil {
		t.Fatal(e)
	}
	asRow(t, request(server, "GET", base+"/asset-metadata", nil, cookie, ""), 200)
	asRow(t, request(server, "GET", base+"/asset-organization/commands/"+cmd.CommandID, nil, cookie, ""), 200)
	asRow(t, request(server, "POST", base+"/asset-organization/preview", input, cookie, csrf), 403)
	asRow(t, request(server, "POST", base+"/commands", cmd, cookie, csrf), 403)
}
