package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http/httptest"
	"orafo/internal/captionfonts"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"os"
	"strings"
	"sync"
	"testing"
)

func TestProductVisualMethodHTTPActualPackageOriginalReceiptAndZIPImport(t *testing.T) {
	runProductVisualPackageRoundTrip(t, false, "")
}
func TestProductVisualMethodHTTPFixedOldBrandRoundTrip(t *testing.T) {
	runProductVisualPackageRoundTrip(t, true, "")
}
func TestProductVisualMethodHTTPReceivedPackageRejectsChangedSourceAndBytes(t *testing.T) {
	for _, reason := range []string{"withdrawn", "tampered"} {
		t.Run(reason, func(t *testing.T) { runProductVisualPackageRoundTrip(t, false, reason) })
	}
}
func runProductVisualPackageRoundTrip(t *testing.T, withBrand bool, reject string) {
	f := newProductMethodFixture(t)
	ctx := context.Background()
	f.request.Input.Outputs = []string{"square", "portrait", "landscape"}
	if reject != "" {
		f.request.Input.Outputs = []string{"square"}
	}
	f.confirmNoPackagingText(t)
	copyID := domain.ID()
	f.request.Input.Copy = []domain.ProductVisualCopyV1{{ID: copyID, Text: "作者明确填写的文案", Nature: "marketing", FactKeys: []string{}}}
	private := domain.ID()
	f.command(t, "entity.create", domain.Row{"id": private, "type": "note", "title": "DO_NOT_EXPORT_TITLE", "content": "DO_NOT_EXPORT_PRIVATE_BODY", "properties": domain.Row{}}, nil)
	var logo *domain.ProductVisualDesignLayerV1
	var fixedRevision, nextRevision, pinID string
	if withBrand {
		logo, fixedRevision, nextRevision, pinID = f.fixedBrand(t)
	}
	admitted, bg := f.selectedBackground(t)
	for _, size := range f.request.Input.Outputs {
		request := f.designRequest(t, admitted, bg, size)
		request.Properties.Elements = append(request.Properties.Elements, domain.ProductVisualDesignLayerV1{ID: copyID, Type: "text", X: 100, Y: 120, Width: 700, Height: 120, Opacity: 1, Text: f.request.Input.Copy[0].Text, FontFamily: "noto-sans-sc-v1", FontSize: 28, FontWeight: 400, LineHeight: 1.5, Color: "#24282c"})
		if logo != nil {
			request.Properties.Elements = append(request.Properties.Elements, *logo)
		}
		if withBrand {
			bad := request
			props := *request.Properties
			props.Elements = append([]domain.ProductVisualDesignLayerV1{}, props.Elements...)
			props.Elements[len(props.Elements)-1].BrandRef = nil
			bad.Properties = &props
			if _, err := f.a.ProductVisualLocal.PreviewProductVisualDesign(ctx, f.scope, bad); err == nil {
				t.Fatal("fixed brand logo lost its source reference")
			}
		}
		design := f.previewDesign(t, request)
		if withBrand {
			if _, err := f.store.Execute(ctx, f.p, design.Command); err == nil {
				t.Fatal("generic design command bypassed fixed brand admission")
			}
		}
		f.applyDesign(t, design)
		accepted := f.acceptRender(t, f.renderRequest(t, admitted, design))
		plan, e := f.a.Repo.Production(ctx, accepted.Preview.RenderID)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = f.execute(t, plan); e != nil {
			t.Fatal(e)
		}
		output, e := f.a.ProductVisualLocal.ProductVisualMethodOutput(ctx, f.scope, f.request.InvocationID, plan.ID)
		if e != nil {
			t.Fatal(e)
		}
		reviewed, e := f.a.ProductVisualLocal.RecordProductVisualReview(ctx, f.p, f.project.ID, f.reviewRequest(t, admitted, output))
		if e != nil || reviewed.State != "accepted" {
			t.Fatal(e, reviewed.Code)
		}
	}
	base := "/api/v1/projects/" + f.project.ID + "/product-visual-methods/invocations/" + f.request.InvocationID
	in := domain.ProductVisualPackageRequestV1{Action: f.background(t, admitted).Action, Name: "商品 <>& 中文\n固定包", Version: "1.0.0"}
	response := request(f.s, "POST", base+"/package-preview", in, f.cookie, f.csrf)
	asRow(t, response, 200)
	var preview domain.ProductVisualPackagePreviewV1
	if e := json.Unmarshal(response.Body.Bytes(), &preview); e != nil {
		t.Fatal(e)
	}
	body := ProductVisualPackageHTTPV1{Request: domain.PublishProductVisualPackageV1{Request: in, ExpectedPreviewDigest: preview.Digest}, EditLeases: []domain.EditLeaseProof{{ResourceKind: "mask", ResourceID: domain.ID(), ClientID: domain.ID(), Generation: 0, Token: "synthetic-bad-proof"}}}
	failed := request(f.s, "POST", base+"/packages", body, f.cookie, f.csrf)
	if failed.Code < 400 {
		t.Fatal("invalid renewable proof accepted")
	}
	get := base + "/packages/" + in.Action.MessageID + "?branchId=" + f.scope.BranchID
	receivedResponse := request(f.s, "GET", get, nil, f.cookie, "")
	asRow(t, receivedResponse, 200)
	var received data.ProductVisualPackageReceiptV1
	if e := json.Unmarshal(receivedResponse.Body.Bytes(), &received); e != nil || received.State != "received" {
		t.Fatal("temporary failure lost original", e, receivedResponse.Body.String())
	}
	var count int
	if e := f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE id=$1`, received.CommandID).Scan(&count); e != nil || count != 0 {
		t.Fatal("GET executed received command", count, e)
	}
	body.EditLeases = []domain.EditLeaseProof{}
	if reject != "" {
		if reject == "withdrawn" {
			var rev int64
			if e := f.store.Pool.QueryRow(ctx, `SELECT revision FROM entity_detail_documents WHERE id=$1`, f.identity.DocumentID).Scan(&rev); e != nil {
				t.Fatal(e)
			}
			f.command(t, "entityDetails.withdraw", domain.Row{"id": f.identity.DocumentID, "versionId": f.identity.VersionID, "reason": "明确撤回商品资料"}, map[string]int64{f.identity.DocumentID: rev})
		} else {
			var key string
			if e := f.store.Pool.QueryRow(ctx, `SELECT prepared->'asset'->>'storage_key' FROM product_visual_method_package_operations WHERE message_id=$1`, in.Action.MessageID).Scan(&key); e != nil {
				t.Fatal(e)
			}
			file, e := f.assets.Path(key)
			if e != nil {
				t.Fatal(e)
			}
			if e = os.WriteFile(file, []byte("changed local staged ZIP"), 0600); e != nil {
				t.Fatal(e)
			}
		}
		response := request(f.s, "POST", base+"/packages", body, f.cookie, f.csrf)
		asRow(t, response, 200)
		var denied data.ProductVisualPackageReceiptV1
		if e := json.Unmarshal(response.Body.Bytes(), &denied); e != nil || denied.State != "rejected" || denied.RequestHash != received.RequestHash || denied.CanonicalRequest != received.CanonicalRequest || denied.AssetID != "" || denied.Result != nil {
			t.Fatal("durable rejected original", e, response.Body.String())
		}
		for _, verb := range []string{"GET", "POST"} {
			again := request(f.s, verb, get, nil, f.cookie, "")
			if verb == "POST" {
				again = request(f.s, verb, base+"/packages", body, f.cookie, f.csrf)
			}
			asRow(t, again, 200)
			if !bytes.Equal(again.Body.Bytes(), response.Body.Bytes()) {
				t.Fatal("rejected replay mutated")
			}
		}
		if e := f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM commands WHERE id=$1)+(SELECT count(*) FROM product_visual_method_packages WHERE invocation_id=$2)`, received.CommandID, f.request.InvocationID).Scan(&count); e != nil || count != 0 {
			t.Fatal("rejected registered command or package", e, count)
		}
		productRenderWire(t, "http-package-rejected", denied)
		return
	}
	var wg sync.WaitGroup
	results := make([][]byte, 4)
	codes := make([]int, 4)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r := request(f.s, "POST", base+"/packages", body, f.cookie, f.csrf)
			results[i] = append([]byte(nil), r.Body.Bytes()...)
			codes[i] = r.Code
		}(i)
	}
	wg.Wait()
	for i := range results {
		if codes[i] != 200 || !bytes.Equal(results[0], results[i]) {
			t.Fatal("same-ID package race", i, codes[i], string(results[i]))
		}
	}
	var saved data.ProductVisualPackageReceiptV1
	if e := json.Unmarshal(results[0], &saved); e != nil || saved.State != "applied" {
		t.Fatal(e, string(results[0]))
	}
	got := request(f.s, "GET", get, nil, f.cookie, "")
	asRow(t, got, 200)
	if !bytes.Equal(got.Body.Bytes(), results[0]) {
		t.Fatal("lost accepted reply GET differs")
	}
	if !strings.Contains(saved.CanonicalRequest, `\u003c\u003e\u0026`) {
		t.Fatal("canonical Go text not retained")
	}
	if e := f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE id=$1`, saved.CommandID).Scan(&count); e != nil || count != 1 {
		t.Fatal("duplicate original package command", count, e)
	}
	if len(saved.Result.Changes) < 2 {
		t.Fatal("complete original changes missing")
	}
	file, e := f.assets.Resolve(ctx, f.p, saved.AssetID)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(file)
	if e != nil {
		t.Fatal(e)
	}
	hash := sha256.Sum256(raw)
	if hex.EncodeToString(hash[:]) != preview.ArchiveSHA256 || int64(len(raw)) != preview.ArchiveBytes {
		t.Fatal("actual registered archive differs")
	}
	viewResponse := request(f.s, "GET", base+"?branchId="+f.scope.BranchID, nil, f.cookie, "")
	asRow(t, viewResponse, 200)
	var view harness.ProductVisualMethodViewV1
	if e = json.Unmarshal(viewResponse.Body.Bytes(), &view); e != nil || len(view.Packages) != 1 || view.CanAct || len(view.Renders) != 3 || len(view.Designs) != 3 {
		t.Fatal("actual finished projection", e, viewResponse.Body.String())
	}
	download := request(f.s, "GET", base+"/package-files/"+preview.Manifest.ID+"?branchId="+f.scope.BranchID, nil, f.cookie, "")
	if download.Code != 200 || !bytes.Equal(download.Body.Bytes(), raw) {
		t.Fatal("actual authorized download differs", download.Code, download.Body.String())
	}
	productRenderWire(t, "http-package-current-view", view)
	z, e := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if e != nil {
		t.Fatal(e)
	}
	if len(z.File) != 5 {
		t.Fatal("outer fixed file list", len(z.File))
	}
	var source []byte
	for _, entry := range z.File {
		b, e := readArchiveFile(entry, 100<<20)
		if e != nil {
			t.Fatal(e)
		}
		if strings.Contains(string(b), "DO_NOT_EXPORT_PRIVATE") {
			t.Fatal("unrelated content exported")
		}
		if entry.Name == "source.orafo.zip" {
			source = b
		}
		for _, output := range preview.Manifest.Outputs {
			if entry.Name == output.Path {
				sha := sha256.Sum256(b)
				if hex.EncodeToString(sha[:]) != output.Output.PNG.SHA256 || int64(len(b)) != output.Output.PNG.Bytes {
					t.Fatal("PNG ZIP entry changed")
				}
			}
		}
	}
	inner, e := zip.NewReader(bytes.NewReader(source), int64(len(source)))
	if e != nil {
		t.Fatal(e)
	}
	for _, entry := range inner.File {
		b, e := readArchiveFile(entry, 100<<20)
		if e != nil {
			t.Fatal(e)
		}
		if strings.Contains(string(b), "DO_NOT_EXPORT") {
			t.Fatal("unrelated source graph content leaked")
		}
	}
	// Import the actual inner ZIP through the existing multipart product route.
	var upload bytes.Buffer
	m := multipart.NewWriter(&upload)
	part, e := m.CreateFormFile("file", "source.orafo.zip")
	if e != nil {
		t.Fatal(e)
	}
	part.Write(source)
	m.WriteField("name", "固定商品源工程实际ZIP重导入")
	m.Close()
	req := httptest.NewRequest("POST", "/api/v1/projects/import", &upload)
	req.AddCookie(f.cookie)
	req.Header.Set("X-CSRF-Token", f.csrf)
	req.Header.Set("Content-Type", m.FormDataContentType())
	req.Header.Set("Idempotency-Key", domain.ID())
	w := httptest.NewRecorder()
	f.s.ServeHTTP(w, req)
	asRow(t, w, 201)
	var imported data.ImportResult
	if e = json.Unmarshal(w.Body.Bytes(), &imported); e != nil {
		t.Fatal(e)
	}
	snapshot, e := f.store.Snapshot(ctx, f.p, imported.Project.ID)
	if e != nil {
		t.Fatal(e)
	}
	designs, texts, originals := 0, 0, 0
	for _, r := range snapshot.Entities {
		if r["type"] != "design" {
			continue
		}
		designs++
		props := domain.DecodeRow(r["properties"])
		layers, _ := props["elements"].([]any)
		for _, layer := range layers {
			v := domain.DecodeRow(layer)
			if v["type"] == "text" && v["text"] == f.request.Input.Copy[0].Text {
				texts++
			}
		}
	}
	for _, a := range snapshot.Assets {
		if a["sha256"] == f.request.Input.Source.Original.SHA256 {
			originals++
		}
	}
	if designs != 3 || texts != 3 || originals != 1 {
		t.Fatal("actual editable package incomplete", designs, texts, originals)
	}
	if withBrand {
		if len(snapshot.BrandKitPins) != 1 {
			t.Fatal("fixed brand pin missing")
		}
		var pin domain.BrandPin
		if e = json.Unmarshal(productHTTPJSON(snapshot.BrandKitPins[0]["document"]), &pin); e != nil || len(pin.Versions) != 1 || pin.CurrentRevisionID != fixedRevision || pin.Versions[0].RevisionID != fixedRevision || !pin.SourceAudit {
			t.Fatal("fixed projection lost original brand", pin, e)
		}
		var actualHead string
		if e = f.store.Pool.QueryRow(ctx, `SELECT document->>'currentRevisionId' FROM project_brand_kit_pins WHERE id=$1`, pinID).Scan(&actualHead); e != nil || actualHead != nextRevision {
			t.Fatal("export modified actual current brand", actualHead, e)
		}
		refs := 0
		for _, entity := range snapshot.Entities {
			layers, _ := domain.DecodeRow(entity["properties"])["elements"].([]any)
			for _, layer := range layers {
				ref := domain.DecodeRow(domain.DecodeRow(layer)["brandRef"])
				if domain.String(ref, "revisionId") == fixedRevision {
					refs++
				}
			}
		}
		if refs != 3 {
			t.Fatal("import lost editable fixed brand layer", refs)
		}
	}
	if f.calls.Load() != 1 {
		t.Fatal("packaging unexpectedly generated", f.calls.Load())
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1 AND workspace_id=$2`, f.p.UserID, f.p.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	readonly := request(f.s, "GET", get, nil, f.cookie, "")
	asRow(t, readonly, 200)
	if !bytes.Equal(readonly.Body.Bytes(), results[0]) {
		t.Fatal("permission downgrade lost original")
	}
	productRenderWire(t, "http-package-preview", preview)
	productRenderWire(t, "http-package-received", received)
	productRenderWire(t, "http-package-applied", saved)
	productRenderWire(t, "http-package-reimported", snapshot)
}

func (f *productMethodFixture) fixedBrand(t *testing.T) (*domain.ProductVisualDesignLayerV1, string, string, string) {
	t.Helper()
	ctx := context.Background()
	img := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 4; x++ {
			img.SetNRGBA(x, y, color.NRGBA{55, 99, 33, 255})
		}
	}
	var pngBytes bytes.Buffer
	if e := png.Encode(&pngBytes, img); e != nil {
		t.Fatal(e)
	}
	asset, _, e := f.assets.Register(ctx, f.p, f.project.ID, "", "fixed-logo.png", "image/png", bytes.NewReader(pngBytes.Bytes()))
	if e != nil {
		t.Fatal(e)
	}
	font, e := captionfonts.Lookup("noto-sans-sc-v1")
	if e != nil {
		t.Fatal(e)
	}
	body := domain.BrandDocument{Version: 1, Logos: []domain.BrandLogo{{ID: domain.ID(), Name: "真实合成Logo", Purpose: "primary", MinimumWidth: 4, Original: domain.BrandAssetRef{AssetID: asset.ID, ProjectID: f.project.ID, SHA256: asset.SHA256, MIME: "image/png", Bytes: int64(pngBytes.Len()), Width: 4, Height: 2}}}, Colors: []domain.BrandColor{{ID: domain.ID(), Name: "固定绿色", Hex: "#225544"}}, Fonts: []domain.BrandFont{{ID: domain.ID(), Role: "body", Family: font.Family, SourceURL: font.Source, LicenseNote: font.License, FontID: font.ID, SHA256: font.SHA256}}, Prohibited: []domain.BrandRule{}, Tone: "固定原品牌语气"}
	kit, old, newID, pin := domain.ID(), domain.ID(), domain.ID(), domain.ID()
	run := func(kind string, payload domain.Row, revs map[string]int64) {
		t.Helper()
		c := domain.Command{CommandID: domain.ID(), CorrelationID: domain.ID(), SchemaVersion: 1, Type: kind, WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.scope.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: revs, Payload: productHTTPJSON(payload)}
		asRow(t, request(f.s, "POST", "/api/v1/projects/"+f.project.ID+"/brand-kits/commands", httpLeaseCommand(t, f.s, f.cookie, f.csrf, c), f.cookie, f.csrf), 200)
	}
	run("brandKit.create", domain.Row{"id": kit, "name": "原固定品牌", "document": body}, nil)
	run("brandKit.publish", domain.Row{"id": kit, "revisionId": old, "bodyHash": domain.BrandHash(body), "note": "核对原件"}, map[string]int64{kit: 1})
	impact, e := f.store.BrandImpact(ctx, f.p, f.project.ID, f.scope.BranchID, kit, old)
	if e != nil {
		t.Fatal(e)
	}
	run("brandKit.pin", domain.Row{"id": pin, "kitId": kit, "revisionId": old, "impactDigest": impact["digest"]}, nil)
	originalHash := domain.BrandHash(body)
	f.request.Input.Source.Brand = &domain.ProductVisualBrandV1{PinID: pin, PinRevision: 1, KitID: kit, RevisionID: old, RevisionHash: originalHash}
	f.request.Input.BrandUse = &domain.ProductVisualBrandUseV1{LogoVariantID: body.Logos[0].ID, FontID: font.ID, ColorIDs: []string{body.Colors[0].ID}}
	body.Tone = "后来的品牌语气，本包不得自动切换"
	run("brandKit.save", domain.Row{"id": kit, "name": "原固定品牌", "document": body}, map[string]int64{kit: 2})
	run("brandKit.publish", domain.Row{"id": kit, "revisionId": newID, "bodyHash": domain.BrandHash(body), "note": "新的固定版本"}, map[string]int64{kit: 3})
	impact, e = f.store.BrandImpact(ctx, f.p, f.project.ID, f.scope.BranchID, kit, newID)
	if e != nil {
		t.Fatal(e)
	}
	run("brandKit.pin", domain.Row{"id": pin, "kitId": kit, "revisionId": newID, "impactDigest": impact["digest"]}, map[string]int64{pin: 1})
	layer := &domain.ProductVisualDesignLayerV1{ID: domain.ID(), Type: "image", AssetID: asset.ID, X: 60, Y: 25, Width: 40, Height: 20, Opacity: 1, BrandRef: &domain.BrandLayerRef{KitID: kit, RevisionID: old, RevisionHash: originalHash, VariantID: body.Logos[0].ID, SourceAssetID: asset.ID, AssetID: asset.ID, SHA256: asset.SHA256}}
	return layer, old, newID, pin
}
