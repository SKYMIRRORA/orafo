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
	"orafo/internal/media"
	"orafo/internal/objectstore"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestExtendedDeliveryRealRendersFrozenSourceAndTwoImports(t *testing.T) {
	if _, e := exec.LookPath("ffmpeg"); e != nil {
		t.Skip("ffmpeg required for actual horizontal/vertical rendering")
	}
	api, store := testAPI(t)
	ctx := context.Background()
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "扩展交付验收", "password": "local-test-password"}, nil, "")
	session := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := domain.String(session, "csrfToken")
	user, workspace := domain.String(domain.DecodeRow(session["user"]), "id"), domain.String(domain.DecodeRow(session["workspace"]), "id")
	p := data.Principal{UserID: user, WorkspaceID: workspace, Role: "owner"}
	project := asRow(t, request(api, "POST", "/api/v1/projects", domain.Row{"name": "真实横竖输出与固定源工程", "kind": "blank"}, cookie, csrf), 201)
	id, branch := domain.String(project, "id"), domain.String(project, "branchId")
	makeCommand := func(kind string, payload any, revs map[string]int64) domain.Command {
		b, _ := json.Marshal(payload)
		return domain.Command{CommandID: domain.ID(), Type: kind, SchemaVersion: 1, WorkspaceID: workspace, ProjectID: id, BranchID: branch, Actor: domain.Actor{Kind: "user", ID: user}, Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: revs, Payload: b, CorrelationID: domain.ID()}
	}
	cp, base, query := "/api/v1/projects/"+id+"/commands", "/api/v1/projects/"+id+"/delivery", "?branchId="+branch
	img := image.NewRGBA(image.Rect(0, 0, 320, 180))
	for y := 0; y < 180; y++ {
		for x := 0; x < 320; x++ {
			img.Set(x, y, color.RGBA{byte(x % 255), byte(y), 80, 255})
		}
	}
	var pngBytes bytes.Buffer
	png.Encode(&pngBytes, img)
	asset, take, e := api.Assets.Register(ctx, p, id, "", "可编辑原件.png", "image/png", bytes.NewReader(pngBytes.Bytes()))
	if e != nil {
		t.Fatal(e)
	}
	snap, e := store.Snapshot(ctx, p, id)
	if e != nil {
		t.Fatal(e)
	}
	track := domain.String(snap.Tracks[0], "id")
	// Isolated DB fixture: real editor primitives and immutable uploaded image.
	_, e = store.Pool.Exec(ctx, `INSERT INTO clips(id,workspace_id,project_id,branch_id,timeline_id,entity_id,take_id,kind,track_id,start_tick,source_in_tick,duration_tick) VALUES($1,$2,$3,$4,$5,$6,$7,'media',$8,0,0,1000)`, domain.ID(), workspace, id, branch, snap.Project.TimelineID, take.EntityID, take.ID, track)
	if e != nil {
		t.Fatal(e)
	}
	snap, e = store.Snapshot(ctx, p, id)
	if e != nil {
		t.Fatal(e)
	}
	renderIDs := []string{domain.ID(), domain.ID()}
	dimensions := [][2]int{{320, 180}, {180, 320}}
	for i, dim := range dimensions {
		output := filepath.Join(t.TempDir(), "actual.mp4")
		report, e := media.Render(ctx, snap, func(ctx context.Context, id string) (string, error) { return api.Assets.Resolve(ctx, p, id) }, output, media.Options{Mode: "final", Width: dim[0], Height: dim[1]})
		if e != nil {
			t.Fatal(e)
		}
		if report.Width != dim[0] || report.Height != dim[1] || report.DurationSeconds != 1 {
			t.Fatalf("wrong actual render %+v", report)
		}
		hash, size, e := objectstore.HashFile(output)
		if e != nil {
			t.Fatal(e)
		}
		f, e := os.Open(output)
		if e != nil {
			t.Fatal(e)
		}
		row, e := api.Assets.PrepareArchive(ctx, p, "actual.mp4", hash, size, f)
		f.Close()
		if e != nil {
			t.Fatal(e)
		}
		aid := domain.ID()
		_, e = store.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key,width,height,duration_ms,metadata) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, aid, workspace, id, row["name"], row["mime_type"], row["size"], row["sha256"], row["storage_key"], row["width"], row["height"], row["duration_ms"], row["metadata"])
		if e != nil {
			t.Fatal(e)
		}
		raw, _ := json.Marshal(snap)
		options, _ := json.Marshal(media.Options{Mode: "final", Width: dim[0], Height: dim[1]})
		rb, _ := json.Marshal(report)
		_, e = store.Pool.Exec(ctx, `INSERT INTO media_exports(id,workspace_id,project_id,actor_id,request_hash,snapshot,options,state,asset_id,report) VALUES($1,$2,$3,$4,'actual-ffmpeg',$5,$6,'succeeded',$7,$8)`, renderIDs[i], workspace, id, user, raw, options, aid, rb)
		if e != nil {
			t.Fatal(e)
		}
	}
	briefID := domain.String(snap.Brief, "id")
	requirements := []domain.DeliverableRequirement{{ID: domain.ID(), Title: "横版", Role: "video", Format: "mp4", Width: 320, Height: 180, AspectRatio: "16:9", DurationSeconds: 1, Quantity: 1, Required: true, ApproverID: user}, {ID: domain.ID(), Title: "竖版", Role: "video", Format: "mp4", Width: 180, Height: 320, AspectRatio: "9:16", DurationSeconds: 1, Quantity: 1, Required: true, ApproverID: user}, {ID: domain.ID(), Title: "固定源工程", Role: "source-project", Format: "zip", Quantity: 1, Required: true, ApproverID: user}, {ID: domain.ID(), Title: "使用说明", Role: "notes", Format: "md", Quantity: 1, Required: true, ApproverID: user}}
	doc := domain.BriefDocument{SchemaVersion: 1, Goal: "验证横竖实际产物及可编辑源工程", Deliverables: requirements}
	asRow(t, request(api, "POST", cp, makeCommand("brief.updateDocument", domain.Row{"id": briefID, "document": doc, "source": "真实交付扩展验收"}, map[string]int64{briefID: 1}), cookie, csrf), 200)
	bindings := []domain.DeliveryBinding{{RequirementID: requirements[0].ID, Kind: "video", RenderID: renderIDs[0], Language: "不适用"}, {RequirementID: requirements[1].ID, Kind: "video", RenderID: renderIDs[1], Language: "不适用"}, {RequirementID: requirements[2].ID, Kind: "source-project", RenderID: renderIDs[0], Language: "不适用"}, {RequirementID: requirements[3].ID, Kind: "notes", Text: "# 使用说明\n这是明确冻结的中文版本。", Language: "中文"}}
	draftID, deliveryID := domain.ID(), domain.ID()
	asRow(t, request(api, "POST", cp, makeCommand("delivery.saveDraft", domain.Row{"id": draftID, "briefId": briefID, "bindings": bindings}, map[string]int64{draftID: 0, briefID: 2}), cookie, csrf), 200)
	// Current entity changes after rendering cannot leak into frozen source ZIP.
	cmd := makeCommand("entity.update", domain.Row{"id": take.EntityID, "title": "当前新版标题，不可泄露到旧源工程"}, map[string]int64{take.EntityID: 1})
	cmd.Scope.EntityIDs = []string{take.EntityID}
	asRow(t, request(api, "POST", cp, cmd, cookie, csrf), 200)
	contextRow := asRow(t, request(api, "GET", base+query, nil, cookie, ""), 200)
	pf := domain.DecodeRow(contextRow["preflight"])
	if pf["ready"] != true {
		t.Fatalf("not ready %+v", pf)
	}
	asRow(t, request(api, "GET", base+"/source/"+renderIDs[0]+query, nil, cookie, ""), 200)
	freeze := makeCommand("delivery.freeze", domain.Row{"id": deliveryID, "draftId": draftID}, map[string]int64{id: int64(domain.Number(contextRow, "projectRevision")), briefID: 2, draftID: 1})
	asRow(t, request(api, "POST", base+"/freeze", freeze, cookie, csrf), 200)
	fixed := asRow(t, request(api, "GET", base+"/"+deliveryID+query, nil, cookie, ""), 200)
	files := deliveryFilesHTTP(domain.DecodeRow(fixed["delivery"])["files"])
	var source domain.DeliveryFile
	for _, f := range files {
		if f.Kind == "source-project" {
			source = f
		}
		if f.Kind == "notes" {
			path, e := api.Assets.Resolve(ctx, p, f.AssetID)
			if e != nil {
				t.Fatal(e)
			}
			body, _ := os.ReadFile(path)
			if string(body) != bindings[3].Text {
				t.Fatal("notes bytes changed")
			}
		}
	}
	sourcePath, e := api.Assets.Resolve(ctx, p, source.AssetID)
	if e != nil {
		t.Fatal(e)
	}
	sourceBytes, e := os.ReadFile(sourcePath)
	if e != nil {
		t.Fatal(e)
	}
	zr, e := zip.NewReader(bytes.NewReader(sourceBytes), int64(len(sourceBytes)))
	if e != nil {
		t.Fatal(e)
	}
	var packed domain.Snapshot
	for _, f := range zr.File {
		if f.Name == "project.orafo.json" {
			r, _ := f.Open()
			b, _ := io.ReadAll(r)
			r.Close()
			if e = json.Unmarshal(b, &packed); e != nil {
				t.Fatal(e)
			}
		}
	}
	if len(packed.Assets) != 1 || len(packed.Clips) != 1 || packed.Entities[0]["title"] == "当前新版标题，不可泄露到旧源工程" || source.Source.SnapshotSHA256 == "" {
		t.Fatal("source not frozen editable dependency graph")
	}
	importZip := func(body []byte) domain.Row {
		var buf bytes.Buffer
		m := multipart.NewWriter(&buf)
		part, _ := m.CreateFormFile("file", "source.zip")
		part.Write(body)
		m.Close()
		req := httptest.NewRequest("POST", "/api/v1/projects/import", &buf)
		req.AddCookie(cookie)
		req.Header.Set("Content-Type", m.FormDataContentType())
		req.Header.Set("X-CSRF-Token", csrf)
		req.Header.Set("Idempotency-Key", domain.ID())
		w := httptest.NewRecorder()
		api.ServeHTTP(w, req)
		return domain.DecodeRow(asRow(t, w, 201)["project"])
	}
	first := importZip(sourceBytes)
	firstID, firstBranch := domain.String(first, "id"), domain.String(first, "branchId")
	firstSnap, e := store.Snapshot(ctx, p, firstID)
	if e != nil {
		t.Fatal(e)
	}
	if len(firstSnap.Clips) != 1 || len(firstSnap.Takes) != 1 || len(firstSnap.Assets) != 1 || domain.String(firstSnap.Assets[0], "sha256") != asset.SHA256 || domain.String(firstSnap.Takes[0], "assetId") != domain.String(firstSnap.Assets[0], "id") || domain.String(firstSnap.Assets[0], "id") == asset.ID {
		t.Fatal("first import lost remapped source dependency")
	}
	reexport := request(api, "GET", "/api/v1/projects/"+firstID+"/export?format=zip&branchId="+firstBranch, nil, cookie, "")
	if reexport.Code != 200 {
		t.Fatal(reexport.Body.String())
	}
	second := importZip(reexport.Body.Bytes())
	secondSnap, e := store.Snapshot(ctx, p, domain.String(second, "id"))
	if e != nil {
		t.Fatal(e)
	}
	if len(secondSnap.Clips) != 1 || len(secondSnap.Assets) != 1 || domain.String(secondSnap.Assets[0], "sha256") != asset.SHA256 || secondSnap.Clips[0]["takeId"] != secondSnap.Takes[0]["id"] {
		t.Fatal("second import no longer editable")
	}
	round := domain.DecodeRow(fixed["round"])
	asRow(t, request(api, "POST", cp, makeCommand("review.decide", domain.Row{"roundId": round["id"], "decision": "approved", "note": "核验真实横竖视频、源工程及说明"}, map[string]int64{domain.String(round, "id"): 1}), cookie, csrf), 200)
	asRow(t, request(api, "POST", base+"/seal", makeCommand("delivery.seal", domain.Row{"id": domain.ID(), "deliveryRevisionId": deliveryID}, map[string]int64{deliveryID: 1, domain.String(round, "id"): 2}), cookie, csrf), 200)
	download := func() []byte {
		w := request(api, "GET", base+"/"+deliveryID+"/download"+query, nil, cookie, "")
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
		return w.Body.Bytes()
	}
	old := download()
	bindings[3].Text = "# 使用说明\n第二版补充。"
	asRow(t, request(api, "POST", cp, makeCommand("delivery.saveDraft", domain.Row{"id": draftID, "briefId": briefID, "bindings": bindings}, map[string]int64{draftID: 1, briefID: 2}), cookie, csrf), 200)
	contextRow = asRow(t, request(api, "GET", base+query, nil, cookie, ""), 200)
	secondD := domain.ID()
	asRow(t, request(api, "POST", base+"/freeze", makeCommand("delivery.freeze", domain.Row{"id": secondD, "draftId": draftID}, map[string]int64{id: int64(domain.Number(contextRow, "projectRevision")), draftID: 2, briefID: 2}), cookie, csrf), 200)
	next := asRow(t, request(api, "GET", base+"/"+secondD+query, nil, cookie, ""), 200)
	if domain.DecodeRow(next["round"])["status"] != "open" || next["package"] != nil || !bytes.Equal(old, download()) {
		t.Fatal("supplement inherited approval or modified old package")
	}
	// A later ordinary whole-project export may contain generated auxiliary ZIP
	// assets as opaque files. Import must not turn those bytes into new approval.
	whole := request(api, "GET", "/api/v1/projects/"+id+"/export?format=zip&branchId="+branch, nil, cookie, "")
	if whole.Code != 200 {
		t.Fatal(whole.Body.String())
	}
	wholeProject := importZip(whole.Body.Bytes())
	wholeContext := asRow(t, request(api, "GET", "/api/v1/projects/"+domain.String(wholeProject, "id")+"/delivery?branchId="+domain.String(wholeProject, "branchId"), nil, cookie, ""), 200)
	if len(wholeContext["revisions"].([]any)) != 0 {
		t.Fatal("opaque source ZIP import inherited delivery approval")
	}
	t.Log("actual FFmpeg landscape/portrait, UTF-8 notes, frozen editable source graph, two import roundtrips, new review and old package SHA passed")
}
