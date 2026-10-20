package httpapi

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"orafo/internal/domain"
	"testing"
)

func TestHTTPBranchUploadExportAndMCPIsolation(t *testing.T) {
	api, _ := testAPI(t)
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "分支制作人", "password": "branch-test-password"}, nil, "")
	ss := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := domain.String(ss, "csrfToken")
	proj := asRow(t, request(api, "POST", "/api/v1/projects", domain.Row{"name": "分支图片", "kind": "blank"}, cookie, csrf), 201)
	projectID := domain.String(proj, "id")
	branchID := domain.ID()
	command := domain.Command{CommandID: domain.ID(), Type: "branch.create", SchemaVersion: 1, WorkspaceID: domain.String(proj, "workspaceId"), ProjectID: projectID, BranchID: domain.String(proj, "branchId"), Actor: domain.Actor{Kind: "user", ID: domain.String(domain.DecodeRow(ss["user"]), "id")}, Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{domain.String(proj, "branchId"): int64(domain.Number(proj, "branchHeadRevision"))}, CorrelationID: domain.ID()}
	command.Payload, _ = json.Marshal(domain.Row{"id": branchID, "name": "新方向"})
	asRow(t, request(api, "POST", "/api/v1/projects/"+projectID+"/commands", command, cookie, csrf), 200)
	listing := asRow(t, request(api, "GET", "/api/v1/projects/"+projectID+"/branches", nil, cookie, ""), 200)
	for _, item := range listing["items"].([]any) {
		if _, leak := item.(map[string]any)["baseSnapshot"]; leak {
			t.Fatal("branch metadata leaks entire base snapshot")
		}
	}
	var imageBytes bytes.Buffer
	png.Encode(&imageBytes, image.NewRGBA(image.Rect(0, 0, 5, 5)))
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	writer.WriteField("branchId", branchID)
	file, _ := writer.CreateFormFile("file", "branch.png")
	file.Write(imageBytes.Bytes())
	writer.Close()
	r := httptest.NewRequest("POST", "/api/v1/projects/"+projectID+"/assets", &body)
	r.AddCookie(cookie)
	r.Header.Set("X-CSRF-Token", csrf)
	r.Header.Set("Idempotency-Key", "one-branch-upload")
	r.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	api.ServeHTTP(w, r)
	uploaded := asRow(t, w, 201)
	main := asRow(t, request(api, "GET", "/api/v1/projects/"+projectID, nil, cookie, ""), 200)
	fork := asRow(t, request(api, "GET", "/api/v1/projects/"+projectID+"?branchId="+branchID, nil, cookie, ""), 200)
	if len(main["entities"].([]any)) != 0 || len(fork["entities"].([]any)) != 1 || domain.DecodeRow(fork["project"])["branchId"] != branchID {
		t.Fatal("upload crossed branch")
	}
	artifact := domain.DecodeRow(uploaded["asset"])
	download := request(api, "GET", domain.String(artifact, "url"), nil, cookie, "")
	if download.Code != 200 || !bytes.Equal(download.Body.Bytes(), imageBytes.Bytes()) {
		t.Fatal("branch original bytes not preserved")
	}
	archive := request(api, "GET", "/api/v1/projects/"+projectID+"/export?format=zip&branchId="+branchID, nil, cookie, "")
	if archive.Code != 200 {
		t.Fatal(archive.Body.String())
	}
	z, e := zip.NewReader(bytes.NewReader(archive.Body.Bytes()), int64(archive.Body.Len()))
	if e != nil {
		t.Fatal(e)
	}
	found := false
	for _, f := range z.File {
		if f.Name == "project.orafo.json" {
			reader, _ := f.Open()
			b, _ := io.ReadAll(reader)
			reader.Close()
			var v domain.Snapshot
			json.Unmarshal(b, &v)
			if v.Project.BranchID != branchID || len(v.Entities) != 1 {
				t.Fatal("ZIP exported default branch")
			}
			found = true
		}
	}
	if !found {
		t.Fatal("missing editable project")
	}
	inspect := asRow(t, request(api, "POST", "/api/v1/mcp", domain.Row{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": domain.Row{"name": "project.inspect", "arguments": domain.Row{"projectId": projectID, "branchId": branchID}}}, cookie, csrf), 200)
	if inspect["error"] != nil {
		t.Fatal("MCP branch argument rejected", inspect)
	}
	diff := asRow(t, request(api, "GET", "/api/v1/projects/"+projectID+"/branches/"+branchID+"/diff?targetBranchId="+domain.String(proj, "branchId"), nil, cookie, ""), 200)
	if len(diff["items"].([]any)) != 3 {
		t.Fatal("unexpected entity/placement/take diff", diff)
	}
	asRow(t, request(api, "POST", "/api/v1/projects/"+projectID+"/exports", domain.Row{"format": "zip", "branchId": domain.ID()}, cookie, csrf), 404)
}
