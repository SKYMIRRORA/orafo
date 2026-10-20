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
	"orafo/internal/uploads"
	"os"
	"strings"
	"testing"
)

func TestBrandKitsHTTPFixedVersionsGeometryArchiveAndProof(t *testing.T) {
	api, store, ss, owner, cookie := uploadFixture(t)
	ctx := context.Background()
	p := ss.Principal
	csrf := ss.CSRFToken
	cmd := func(proj domain.Project, kind string, payload domain.Row, revs map[string]int64, scope ...string) domain.Command {
		b, _ := json.Marshal(payload)
		return domain.Command{CommandID: domain.ID(), Type: kind, SchemaVersion: 1, WorkspaceID: p.WorkspaceID, ProjectID: proj.ID, BranchID: proj.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: scope}, ExpectedRevisions: revs, Payload: b, CorrelationID: domain.ID()}
	}
	run := func(c domain.Command) domain.Row {
		path := "/api/v1/projects/" + c.ProjectID + "/commands"
		if strings.HasPrefix(c.Type, "brandKit.") {
			path = "/api/v1/projects/" + c.ProjectID + "/brand-kits/commands"
		}
		return asRow(t, request(api, "POST", path, httpLeaseCommand(t, api, cookie, csrf, c), cookie, csrf), 200)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 120, 40))
	for y := 0; y < 40; y++ {
		for x := 0; x < 120; x++ {
			img.SetNRGBA(x, y, color.NRGBA{uint8(x * 2), 110, 90, uint8((x + y) % 256)})
		}
	}
	var pngBytes bytes.Buffer
	if e := png.Encode(&pngBytes, img); e != nil {
		t.Fatal(e)
	}
	u := uploads.Input{ID: domain.ID(), ProjectID: owner.ID, BranchID: owner.BranchID, Name: "精确标识.png", Kind: "image", MIME: "image/png", Size: int64(pngBytes.Len()), SHA256: uploadSum(pngBytes.Bytes())}
	uploadResponse(t, request(api, "POST", "/api/v1/uploads", u, cookie, csrf))
	asRow(t, putPart(api, u, 0, pngBytes.Bytes(), cookie, csrf), 200)
	completed := uploadResponse(t, request(api, "POST", "/api/v1/uploads/"+u.ID+"/complete", domain.Row{}, cookie, csrf))
	a := completed.Result.Asset
	body := domain.BrandDocument{Version: 1, Logos: []domain.BrandLogo{{ID: domain.ID(), Name: "主标识", Purpose: "primary", Original: domain.BrandAssetRef{AssetID: a.ID, ProjectID: owner.ID, SHA256: u.SHA256, MIME: "image/png", Bytes: u.Size, Width: 120, Height: 40}, MinimumWidth: 60, ClearSpace: domain.BrandClearSpace{Top: 2500, Right: 2500, Bottom: 2500, Left: 2500}}}, Colors: []domain.BrandColor{}, Fonts: []domain.BrandFont{}, Prohibited: []domain.BrandRule{}, Tone: "清楚、克制"}
	kit, rid := domain.ID(), domain.ID()
	create := cmd(owner, "brandKit.create", domain.Row{"id": kit, "name": "品牌实库夹具", "document": body}, nil)
	if request(api, "POST", "/api/v1/projects/"+owner.ID+"/commands", create, cookie, csrf).Code < 400 {
		t.Fatal("generic proof bypass")
	}
	run(create)
	pub := cmd(owner, "brandKit.publish", domain.Row{"id": kit, "revisionId": rid, "bodyHash": domain.BrandHash(body), "note": "已核对原件"}, map[string]int64{kit: 1})
	run(pub)
	if run(pub)["replayed"] != true {
		t.Fatal("publication replay lost")
	}
	base := "/api/v1/projects/" + owner.ID + "/brand-kits"
	asRow(t, request(api, "GET", base+"/commands/"+pub.CommandID+"?branchId="+owner.BranchID, nil, cookie, ""), 200)
	asRow(t, request(api, "GET", base+"/commands/"+domain.ID()+"?branchId="+owner.BranchID, nil, cookie, ""), 404)
	first, e := store.CreateProject(ctx, p, "使用项目一", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	second, e := store.CreateProject(ctx, p, "使用项目二", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	pin := func(proj domain.Project, id, revision string, expected int64) {
		impact := asRow(t, request(api, "GET", "/api/v1/projects/"+proj.ID+"/brand-kits/impact?branchId="+proj.BranchID+"&kitId="+kit+"&revisionId="+revision, nil, cookie, ""), 200)
		revs := map[string]int64{}
		if expected > 0 {
			revs[id] = expected
		}
		run(cmd(proj, "brandKit.pin", domain.Row{"id": id, "kitId": kit, "revisionId": revision, "impactDigest": impact["digest"]}, revs))
	}
	pin1, pin2 := domain.ID(), domain.ID()
	pin(first, pin1, rid, 0)
	pin(second, pin2, rid, 0)
	eid, lid := domain.ID(), domain.ID()
	run(cmd(first, "entity.create", domain.Row{"id": eid, "type": "design", "title": "原件像素画板", "properties": domain.Row{"width": 300, "height": 160, "background": "#ffffff", "elements": []any{}}}, nil, eid))
	place := cmd(first, "brandKit.place", domain.Row{"pinId": pin1, "revisionId": rid, "variantId": body.Logos[0].ID, "entityId": eid, "layerId": lid, "x": 30, "y": 30, "width": 120}, map[string]int64{pin1: 1, eid: 1}, eid)
	run(place)
	snap, e := store.Snapshot(ctx, p, first.ID)
	if e != nil {
		t.Fatal(e)
	}
	if len(snap.Assets) != 1 || len(snap.Takes) != 0 {
		t.Fatal("pin fabricated Take or duplicate asset")
	}
	var ent domain.Row
	for _, v := range snap.Entities {
		if v["id"] == eid {
			ent = v
		}
	}
	props := domain.DecodeRow(ent["properties"])
	layers := props["elements"].([]any)
	layer := domain.DecodeRow(layers[0])
	oldRef := domain.DecodeRow(layer["brandRef"])
	if oldRef["revisionId"] != rid || oldRef["sha256"] != u.SHA256 {
		t.Fatal("frozen source lost")
	}
	layer["opacity"] = 0.5
	layers[0] = layer
	bad := cmd(first, "entity.update", domain.Row{"id": eid, "properties": props}, map[string]int64{eid: 2}, eid)
	if response := request(api, "POST", "/api/v1/projects/"+first.ID+"/commands", bad, cookie, csrf); response.Code < 400 || !strings.Contains(response.Body.String(), "brand_geometry") {
		t.Fatal("opacity override accepted")
	}
	layer["opacity"] = 1
	delete(layer, "brandRef")
	bad = cmd(first, "entity.update", domain.Row{"id": eid, "properties": props}, map[string]int64{eid: 2}, eid)
	if response := request(api, "POST", "/api/v1/projects/"+first.ID+"/commands", bad, cookie, csrf); response.Code < 400 || !strings.Contains(response.Body.String(), "brand_source_locked") {
		t.Fatal("source stripped")
	}
	layer["brandRef"] = oldRef
	body.Tone = "发布二，只用于以后明确采用"
	run(cmd(owner, "brandKit.save", domain.Row{"id": kit, "name": "品牌实库夹具", "document": body}, map[string]int64{kit: 2}))
	rid2 := domain.ID()
	run(cmd(owner, "brandKit.publish", domain.Row{"id": kit, "revisionId": rid2, "bodyHash": domain.BrandHash(body), "note": "口吻更新"}, map[string]int64{kit: 3}))
	pin(first, pin1, rid2, 1)
	snap, e = store.Snapshot(ctx, p, first.ID)
	if e != nil {
		t.Fatal(e)
	}
	if domain.DecodeRow(snap.BrandKitPins[0]["document"])["currentRevisionId"] != rid2 {
		t.Fatal("upgrade absent")
	}
	secondSnap, _ := store.Snapshot(ctx, p, second.ID)
	if domain.DecodeRow(secondSnap.BrandKitPins[0]["document"])["currentRevisionId"] != rid {
		t.Fatal("cross-project upgrade")
	}
	for _, v := range snap.Entities {
		if v["id"] == eid && domain.DecodeRow(domain.DecodeRow(v["properties"])["elements"].([]any)[0])["brandRef"].(map[string]any)["revisionId"] != rid {
			t.Fatal("upgrade rewrote adopted logo")
		}
	}
	if _, e = data.ValidateArchiveGraph(snap); e != nil {
		t.Fatal("target archive", e)
	}
	if _, _, e = data.DeliverySourceProject(snap); e != nil {
		t.Fatal("fixed-source dependency", e)
	}
	assetRows := map[string]domain.Row{}
	for _, r := range snap.Assets {
		a, e := store.Asset(ctx, p, domain.String(r, "id"))
		if e != nil {
			t.Fatal(e)
		}
		assetRows[domain.String(r, "id")] = a
	}
	imported, e := store.ImportProject(ctx, p, domain.ID(), data.Hash("brand-target-copy"), "品牌使用项目导入", snap, assetRows, nil)
	if e != nil {
		t.Fatal("target import", e)
	}
	copySnap, _ := store.Snapshot(ctx, p, imported.Project.ID)
	if domain.DecodeRow(copySnap.BrandKitPins[0]["document"])["sourceAudit"] != true {
		t.Fatal("import impersonated publication")
	}
	sourceSnap, e := store.Snapshot(ctx, p, owner.ID)
	if e != nil {
		t.Fatal(e)
	}
	if len(sourceSnap.BrandKits) != 1 || len(sourceSnap.BrandKitRevisions) != 2 {
		t.Fatal("owned master missing")
	}
	if _, e = data.ValidateArchiveGraph(sourceSnap); e != nil {
		t.Fatal(e)
	}
	assetRows = map[string]domain.Row{}
	for _, r := range sourceSnap.Assets {
		a, _ := store.Asset(ctx, p, domain.String(r, "id"))
		assetRows[domain.String(r, "id")] = a
	}
	copied, e := store.ImportProject(ctx, p, domain.ID(), data.Hash("brand-source-copy"), "品牌母版导入", sourceSnap, assetRows, nil)
	if e != nil {
		t.Fatal("source import", e)
	}
	copySnap, _ = store.Snapshot(ctx, p, copied.Project.ID)
	if len(copySnap.BrandKits) != 1 || len(copySnap.BrandKitRevisions) != 0 || copySnap.BrandKits[0]["publishedId"] != nil {
		t.Fatal("import falsely published")
	}
	// Actual archive HTTP bytes pass through staging, not just data-layer import.
	archive := request(api, "GET", "/api/v1/projects/"+first.ID+"/export?format=zip&branchId="+first.BranchID, nil, cookie, "")
	if archive.Code != 200 {
		t.Fatal("target ZIP", archive.Code, archive.Body.String())
	}
	asRow(t, importRequest(api, archive.Body.Bytes(), "品牌目标真实ZIP导入", domain.ID(), cookie, csrf), 201)
	branchID := domain.ID()
	run(cmd(first, "branch.create", domain.Row{"id": branchID, "name": "品牌固定分支"}, map[string]int64{first.BranchID: snap.Project.BranchHeadRevision}, eid))
	branchSnap, e := store.SnapshotBranch(ctx, p, first.ID, branchID)
	if e != nil {
		t.Fatal(e)
	}
	if len(branchSnap.BrandKitPins) != 1 || domain.DecodeRow(branchSnap.BrandKitPins[0]["document"])["currentRevisionId"] != rid2 {
		t.Fatal("branch pin missing")
	}
	if _, e = data.ValidateArchiveGraph(branchSnap); e != nil {
		t.Fatal("branch archive", e)
	}
	badPublish := cmd(owner, "brandKit.publish", domain.Row{"id": kit, "revisionId": domain.ID(), "bodyHash": strings.Repeat("0", 64), "note": "错误hash"}, map[string]int64{kit: 4})
	if w := request(api, "POST", base+"/commands", badPublish, cookie, csrf); w.Code < 400 || !strings.Contains(w.Body.String(), "source_changed") {
		t.Fatal("publish wrong hash", w.Code, w.Body.String())
	}
	stale := cmd(owner, "brandKit.save", domain.Row{"id": kit, "name": "不能覆盖", "document": body}, map[string]int64{kit: 1})
	if w := request(api, "POST", base+"/commands", stale, cookie, csrf); w.Code != 409 {
		t.Fatal("stale draft CAS", w.Code, w.Body.String())
	}
	filePath, e := api.Assets.Resolve(ctx, p, a.ID)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filePath, []byte("corrupted original"), 0600); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { os.WriteFile(filePath, pngBytes.Bytes(), 0600) })
	corrupt := cmd(owner, "brandKit.publish", domain.Row{"id": kit, "revisionId": domain.ID(), "bodyHash": domain.BrandHash(body), "note": "不可发布损坏文件"}, map[string]int64{kit: 4})
	if w := request(api, "POST", base+"/commands", corrupt, cookie, csrf); w.Code < 400 {
		t.Fatal("physical source corruption accepted")
	}
	if e = os.WriteFile(filePath, pngBytes.Bytes(), 0600); e != nil {
		t.Fatal(e)
	}
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="120" height="40"><path d="M10 10h90v20H10z" fill="#006d73"/></svg>`)
	svgInput := uploads.Input{ID: domain.ID(), ProjectID: owner.ID, BranchID: owner.BranchID, Name: "品牌矢量原件.svg", Kind: "brand-svg", MIME: "image/svg+xml", Size: int64(len(svg)), SHA256: uploadSum(svg)}
	uploadResponse(t, request(api, "POST", "/api/v1/uploads", svgInput, cookie, csrf))
	asRow(t, putPart(api, svgInput, 0, svg, cookie, csrf), 200)
	svgUpload := uploadResponse(t, request(api, "POST", "/api/v1/uploads/"+svgInput.ID+"/complete", domain.Row{}, cookie, csrf))
	svgGet := request(api, "GET", "/api/v1/assets/"+svgUpload.Result.Asset.ID+"/file", nil, cookie, "")
	if svgGet.Code != 200 || !bytes.Equal(svgGet.Body.Bytes(), svg) || svgGet.Header().Get("Content-Type") != "application/octet-stream" || !strings.Contains(svgGet.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal("SVG original is not inert byte-exact attachment")
	}
	archive = request(api, "GET", "/api/v1/projects/"+owner.ID+"/export?format=zip&branchId="+owner.BranchID, nil, cookie, "")
	if archive.Code != 200 {
		t.Fatal("SVG source ZIP", archive.Code, archive.Body.String())
	}
	asRow(t, importRequest(api, archive.Body.Bytes(), "品牌母版原件ZIP", domain.ID(), cookie, csrf), 201)
	run(cmd(owner, "brandKit.archive", domain.Row{"id": kit, "archived": true}, map[string]int64{kit: 4}))
	archivedPlace := cmd(first, "brandKit.place", domain.Row{"pinId": pin1, "revisionId": rid2, "variantId": body.Logos[0].ID, "entityId": eid, "layerId": domain.ID(), "x": 170, "y": 80, "width": 120}, map[string]int64{pin1: 2, eid: 2}, eid)
	if w := request(api, "POST", "/api/v1/projects/"+first.ID+"/brand-kits/commands", archivedPlace, cookie, csrf); w.Code < 400 || !strings.Contains(w.Body.String(), "brand_archived") {
		t.Fatal("archived source allowed new adoption", w.Code, w.Body.String())
	}
	targetAsset := domain.String(snap.Assets[0], "id")
	download := request(api, "GET", "/api/v1/assets/"+targetAsset+"/file", nil, cookie, "")
	if download.Code != 200 || !bytes.Equal(download.Body.Bytes(), pngBytes.Bytes()) {
		t.Fatal("archived source broke fixed asset")
	}
	if _, e = store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, p.UserID); e != nil {
		t.Fatal(e)
	}
	asRow(t, request(api, "GET", base+"?branchId="+owner.BranchID, nil, cookie, ""), 200)
	asRow(t, request(api, "POST", base+"/commands", pub, cookie, csrf), 403)
}
