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
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"testing"
)

func TestFixedDeliveryHTTPVerifiedZIPAndOriginalReceipt(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "交付审核", "password": "local-test-password"}, nil, "")
	session := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := domain.String(session, "csrfToken")
	user := domain.String(domain.DecodeRow(session["user"]), "id")
	workspace := domain.String(domain.DecodeRow(session["workspace"]), "id")
	project := asRow(t, request(api, "POST", "/api/v1/projects", domain.Row{"name": "实际 PNG 固定包 HTTP 验收", "kind": "blank"}, cookie, csrf), 201)
	id, branch := domain.String(project, "id"), domain.String(project, "branchId")
	p := data.Principal{UserID: user, WorkspaceID: workspace, Role: "owner"}
	img := image.NewRGBA(image.Rect(0, 0, 128, 72))
	for y := 0; y < 72; y++ {
		for x := 0; x < 128; x++ {
			img.Set(x, y, color.RGBA{30, byte(y + 60), byte(x + 70), 255})
		}
	}
	var raw bytes.Buffer
	if e := png.Encode(&raw, img); e != nil {
		t.Fatal(e)
	}
	asset, e := api.Assets.PrepareArchive(ctx, p, "固定封面.png", data.Hash(raw.String()), int64(raw.Len()), bytes.NewReader(raw.Bytes()))
	if e != nil {
		t.Fatal(e)
	}
	aid := domain.ID()
	_, e = store.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key,width,height) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, aid, workspace, id, asset["name"], asset["mime_type"], asset["size"], asset["sha256"], asset["storage_key"], asset["width"], asset["height"])
	if e != nil {
		t.Fatal(e)
	}
	snap, e := store.Snapshot(ctx, p, id)
	if e != nil {
		t.Fatal(e)
	}
	reqID, draftID, deliveryID := domain.ID(), domain.ID(), domain.ID()
	briefID := domain.String(snap.Brief, "id")
	document := domain.BriefDocument{SchemaVersion: 1, Goal: "实际封面交付", Deliverables: []domain.DeliverableRequirement{{ID: reqID, Title: "固定封面", Format: "png", Required: true, Quantity: 1, ApproverID: user, AspectRatio: "16:9", AssetIDs: []string{}}}}
	makeCommand := func(kind string, payload any, revs map[string]int64) domain.Command {
		b, _ := json.Marshal(payload)
		return domain.Command{CommandID: domain.ID(), Type: kind, SchemaVersion: 1, WorkspaceID: workspace, ProjectID: id, BranchID: branch, Actor: domain.Actor{Kind: "user", ID: user}, Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: revs, Payload: b, CorrelationID: domain.ID()}
	}
	commandPath := "/api/v1/projects/" + id + "/commands"
	base := "/api/v1/projects/" + id + "/delivery"
	query := "?branchId=" + branch
	asRow(t, request(api, "POST", commandPath, makeCommand("brief.updateDocument", domain.Row{"id": briefID, "document": document, "source": "HTTP 验收"}, map[string]int64{briefID: 1}), cookie, csrf), 200)
	asRow(t, request(api, "POST", commandPath, makeCommand("delivery.saveDraft", domain.Row{"id": draftID, "briefId": briefID, "bindings": []domain.DeliveryBinding{{RequirementID: reqID, Kind: "cover", AssetID: aid, Language: "不适用"}}}, map[string]int64{briefID: 2, draftID: 0}), cookie, csrf), 200)
	contextRow := asRow(t, request(api, "GET", base+query, nil, cookie, ""), 200)
	freeze := makeCommand("delivery.freeze", domain.Row{"id": deliveryID, "draftId": draftID}, map[string]int64{briefID: 2, draftID: 1, id: int64(domain.Number(contextRow, "projectRevision"))})
	asRow(t, request(api, "POST", base+"/freeze", freeze, cookie, ""), 403)
	bypass := request(api, "POST", commandPath, freeze, cookie, csrf)
	if !bytes.Contains(bypass.Body.Bytes(), []byte("delivery_preparation_required")) {
		t.Fatal("raw command bypassed physical verification")
	}
	receipt := asRow(t, request(api, "POST", base+"/freeze", freeze, cookie, csrf), 200)
	fixed := asRow(t, request(api, "GET", base+"/"+deliveryID+query, nil, cookie, ""), 200)
	round := domain.DecodeRow(fixed["round"])
	asRow(t, request(api, "POST", commandPath, makeCommand("review.decide", domain.Row{"roundId": round["id"], "decision": "approved", "note": "核对原始 PNG"}, map[string]int64{domain.String(round, "id"): 1}), cookie, csrf), 200)
	seal := makeCommand("delivery.seal", domain.Row{"id": domain.ID(), "deliveryRevisionId": deliveryID}, map[string]int64{deliveryID: 1, domain.String(round, "id"): 2})
	beforeTrial, e := store.FixedDelivery(ctx, p, id, branch, deliveryID)
	if e != nil {
		t.Fatal(e)
	}
	beforeTrialJSON, _ := json.Marshal(beforeTrial["delivery"])
	sealPrepared := httpLeaseCommand(t, api, cookie, csrf, seal)
	afterTrial, e := store.FixedDelivery(ctx, p, id, branch, deliveryID)
	if e != nil {
		t.Fatal(e)
	}
	afterTrialJSON, _ := json.Marshal(afterTrial["delivery"])
	if afterTrial["package"] != nil || !bytes.Equal(beforeTrialJSON, afterTrialJSON) {
		t.Fatal("lease inspection changed the fixed delivery or created a package")
	}
	asRow(t, request(api, "GET", base+"/commands/"+seal.CommandID+query, nil, cookie, ""), 404)
	sealBypass := asRow(t, request(api, "POST", commandPath, sealPrepared, cookie, csrf), 422)
	if domain.String(sealBypass, "code") != "delivery_preparation_required" {
		t.Fatal("ordinary command bypassed actual seal file verification")
	}
	// A corrupted physical original cannot be packaged even with intact DB hashes.
	file := filepath.Join(api.Assets.Root, domain.String(asset, "storage_key"))
	original, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(file, []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	corrupt := request(api, "POST", base+"/seal", sealPrepared, cookie, csrf)
	if corrupt.Code < 400 || !bytes.Contains(corrupt.Body.Bytes(), []byte("checksum_mismatch")) {
		t.Fatalf("corrupt file accepted: %s", corrupt.Body.String())
	}
	if err = os.WriteFile(file, original, 0600); err != nil {
		t.Fatal(err)
	}
	asRow(t, request(api, "POST", base+"/seal", sealPrepared, cookie, csrf), 200)
	download := func() []byte {
		w := request(api, "GET", base+"/"+deliveryID+"/download"+query, nil, cookie, "")
		if w.Code != 200 {
			t.Fatalf("download %d %s", w.Code, w.Body.String())
		}
		return w.Body.Bytes()
	}
	first, second := download(), download()
	if !bytes.Equal(first, second) {
		t.Fatal("fixed ZIP changes between downloads")
	}
	zipReader, err := zip.NewReader(bytes.NewReader(first), int64(len(first)))
	if err != nil {
		t.Fatal(err)
	}
	if len(zipReader.File) != 2 {
		t.Fatal("expected exact file and manifest")
	}
	var manifest domain.Row
	for _, file := range zipReader.File {
		r, _ := file.Open()
		b, _ := io.ReadAll(r)
		r.Close()
		if file.Name == "manifest.json" {
			json.Unmarshal(b, &manifest)
		} else if !bytes.Equal(b, original) {
			t.Fatal("package changed actual pixels")
		}
	}
	if manifest["distribution"] != "workspace-internal-download" || manifest["importPolicy"] == "" {
		t.Fatal("approval portability policy missing")
	}
	// Committed freeze replay succeeds after the Brief changes; it cannot generate D2.
	document.Deliverables[0].Title = "下一版封面"
	asRow(t, request(api, "POST", commandPath, makeCommand("brief.updateDocument", domain.Row{"id": briefID, "document": document, "source": "新需求"}, map[string]int64{briefID: 2}), cookie, csrf), 200)
	replay := asRow(t, request(api, "POST", base+"/freeze", freeze, cookie, csrf), 200)
	if replay["replayed"] != true || replay["eventId"] != receipt["eventId"] {
		t.Fatal("unknown receipt retry mutated fixed outputs")
	}
	if !bytes.Equal(download(), first) {
		t.Fatal("new brief rewrote old zip")
	}
	asRow(t, request(api, "GET", base+"/"+deliveryID+"/download"+query, nil, nil, ""), 401)
	// An editable project ZIP preserves the old delivery as source evidence only.
	archive := request(api, "GET", "/api/v1/projects/"+id+"/export?format=zip&branchId="+branch, nil, cookie, "")
	if archive.Code != 200 {
		t.Fatal(archive.Body.String())
	}
	var imported bytes.Buffer
	m := multipart.NewWriter(&imported)
	filePart, _ := m.CreateFormFile("file", "fixed-source-project.zip")
	filePart.Write(archive.Body.Bytes())
	m.WriteField("name", "固定交付来源导入")
	m.Close()
	req := httptest.NewRequest("POST", "/api/v1/projects/import", &imported)
	req.AddCookie(cookie)
	req.Header.Set("Content-Type", m.FormDataContentType())
	req.Header.Set("X-CSRF-Token", csrf)
	req.Header.Set("Idempotency-Key", domain.ID())
	w := httptest.NewRecorder()
	api.ServeHTTP(w, req)
	importResult := asRow(t, w, 201)
	importProject := domain.DecodeRow(importResult["project"])
	newID, newBranch := domain.String(importProject, "id"), domain.String(importProject, "branchId")
	newContext := asRow(t, request(api, "GET", "/api/v1/projects/"+newID+"/delivery?branchId="+newBranch, nil, cookie, ""), 200)
	if len(newContext["revisions"].([]any)) != 0 {
		t.Fatal("imported source approval authorized new delivery")
	}
	source, err := store.ImportSource(ctx, p, newID)
	if err != nil {
		t.Fatal(err)
	}
	sourceAudit := domain.DecodeRow(source["sourceAudit"])
	if len(sourceAudit["deliveryPackages"].([]any)) != 1 {
		t.Fatal("historical fixed package evidence missing on import")
	}
}
