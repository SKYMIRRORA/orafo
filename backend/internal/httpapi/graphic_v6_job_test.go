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
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"google.golang.org/protobuf/types/known/durationpb"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
)

func graphicHTTPCommand(f assetSearchHTTPFixture, kind string, payload any, revs map[string]int64, entities, usages []string) domain.Command {
	b, _ := json.Marshal(payload)
	if entities == nil {
		entities = []string{}
	}
	return domain.Command{CommandID: domain.ID(), SchemaVersion: 1, Type: kind, WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Scope: domain.Scope{EntityIDs: entities, UsageIDs: usages}, ExpectedRevisions: revs, Payload: b, CorrelationID: domain.ID()}
}
func graphicHTTPPostCommand(t *testing.T, f assetSearchHTTPFixture, c domain.Command) domain.Row {
	t.Helper()
	return asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", httpLeaseCommand(t, f.api, f.cookie, f.csrf, c), f.cookie, f.csrf), 200)
}
func graphicHTTPDoc() domain.DesignDocumentV1 {
	title, sub, font, color := "包装标题", "独立文字层", "noto-sans-sc-v1", "#ffffff"
	a, b := float64(20), float64(12)
	return domain.DesignDocumentV1{Width: 160, Height: 160, Background: "transparent", Elements: []domain.DesignLayerV1{
		{ID: "title", Type: "text", X: 10, Y: 90, Width: 145, Height: 30, Opacity: 1, Text: &title, FontSize: &a, FontFamily: &font, Color: &color},
		{ID: "subtitle", Type: "text", X: 10, Y: 125, Width: 145, Height: 25, Opacity: 1, Text: &sub, FontSize: &b, FontFamily: &font, Color: &color},
	}}
}
func graphicV6Save(t *testing.T, name string, value any) {
	t.Helper()
	root := os.Getenv("ORAFO_GRAPHIC_HTTP_EVIDENCE")
	if root == "" {
		return
	}
	dir := filepath.Join(root, t.Name())
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	var raw []byte
	var e error
	if b, ok := value.([]byte); ok {
		raw = b
	} else {
		raw, e = json.MarshalIndent(value, "", "  ")
	}
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, name), raw, 0600); e != nil {
		t.Fatal(e)
	}
}
func graphicV6Plan(t *testing.T, f assetSearchHTTPFixture) domain.RenderPlanV6 {
	t.Helper()
	w := request(f.api, "GET", "/api/v1/projects/"+f.project.ID+"/render-plan/v6?branchId="+f.project.BranchID+"&width=160&height=160", nil, f.cookie, "")
	asRow(t, w, 200)
	var v domain.RenderPlanResponseV6
	if e := json.Unmarshal(w.Body.Bytes(), &v); e != nil {
		t.Fatal(e)
	}
	if e := domain.ValidateRenderPlanIdentityV6(v.Plan); e != nil {
		t.Fatal(e)
	}
	graphicV6Save(t, "plan-response-"+f.project.ID+".json", w.Body.Bytes())
	return v.Plan
}

func TestGraphicV6HTTPActualTemporalPreviewFixedPackageImportReedit(t *testing.T) {
	address := os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS")
	if address == "" || os.Getenv("ORAFO_GRAPHIC_HTTP_REAL") != "1" {
		t.Skip("requires explicitly isolated actual PG/Temporal/Canvas/FFmpeg")
	}
	f := planHTTPFixture(t)
	captionID := domain.ID()
	captionStyle := domain.DefaultCaptionStyle()
	captionStyle.FontSizeBP = 537
	graphicHTTPPostCommand(t, f, graphicHTTPCommand(f, "caption.upsert", domain.Row{"id": captionID, "text": "真实排版字幕", "startTick": 40, "endTick": 960, "timebase": 1000, "style": captionStyle}, map[string]int64{captionID: 0}, nil, nil))
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	nc, e := client.NewNamespaceClient(client.Options{HostPort: address})
	if e != nil {
		t.Fatal(e)
	}
	namespace := "graphic-v6-http-" + domain.ID()
	e = nc.Register(ctx, &workflowservice.RegisterNamespaceRequest{Namespace: namespace, Description: "Synthetic graphic V6 HTTP/Temporal/archive regression; no provider", WorkflowExecutionRetentionPeriod: durationpb.New(24 * time.Hour)})
	nc.Close()
	if e != nil {
		t.Fatal(e)
	}
	tc, e := client.DialContext(ctx, client.Options{HostPort: address, Namespace: namespace})
	if e != nil {
		t.Fatal(e)
	}
	defer tc.Close()
	w := worker.New(tc, media.PlanTaskQueueV6, worker.Options{WorkerStopTimeout: time.Second, MaxConcurrentActivityExecutionSize: 1, MaxConcurrentWorkflowTaskExecutionSize: 2})
	media.RegisterPlanV6(w, f.store, f.api.Assets)
	if e = w.Start(); e != nil {
		t.Fatal(e)
	}
	defer w.Stop()
	f.api.RenderV6Ready = func(ctx context.Context) error {
		for _, kind := range []enumspb.TaskQueueType{enumspb.TASK_QUEUE_TYPE_WORKFLOW, enumspb.TASK_QUEUE_TYPE_ACTIVITY} {
			v, e := tc.DescribeTaskQueue(ctx, media.PlanTaskQueueV6, kind)
			if e != nil {
				return e
			}
			if len(v.Pollers) == 0 {
				return domain.E("capability_unavailable", "isolated V6 poller missing")
			}
		}
		_, e := f.api.Media.Compiler.ProfileV6(ctx)
		return e
	}
	// The real production decoder and handler are installed at the server's
	// existing render callback seam; no store acceptance shortcut is used.
	f.api.RenderHandler = func(w http.ResponseWriter, r *http.Request) {
		b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 8192))
		if e != nil {
			fail(w, r, e)
			return
		}
		f.api.AcceptRenderV6Request(w, r, b)
	}
	f.api.RenderStatusHandler = f.api.ReadRenderV6
	base := "/api/v1/projects/" + f.project.ID
	query := "?branchId=" + f.project.BranchID
	logo := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			logo.SetRGBA(x, y, color.RGBA{R: 230, G: 190, B: 20, A: 255})
		}
	}
	var logoBytes bytes.Buffer
	if e = png.Encode(&logoBytes, logo); e != nil {
		t.Fatal(e)
	}
	logoAsset := f.upload(t, "graphic-original.png", logoBytes.String())
	snap, e := f.store.Snapshot(ctx, f.actor, f.project.ID)
	if e != nil {
		t.Fatal(e)
	}
	requirements := []domain.DeliverableRequirement{{ID: domain.ID(), Title: "真实包装成片", Role: "video", Format: "mp4", Quantity: 1, Required: true, ApproverID: f.actor.UserID}, {ID: domain.ID(), Title: "可编辑源工程", Role: "source-project", Format: "zip", Quantity: 1, Required: true, ApproverID: f.actor.UserID}}
	briefID := domain.String(snap.Brief, "id")
	graphicHTTPPostCommand(t, f, graphicHTTPCommand(f, "brief.updateDocument", domain.Row{"id": briefID, "document": domain.BriefDocument{SchemaVersion: 1, Goal: "实际动态包装预览、交付及源工程回开", Deliverables: requirements}, "source": "synthetic Graphic V6 regression"}, map[string]int64{briefID: 1}, nil, nil))
	snap, e = f.store.Snapshot(ctx, f.actor, f.project.ID)
	if e != nil {
		t.Fatal(e)
	}
	in := domain.GraphicClipApplyV1{Version: 1, ClipID: domain.ID(), DesignEntityID: domain.ID(), Title: "动态包装", TrackID: domain.String(snap.Clips[0], "trackId"), TitleLayerID: "title", SubtitleLayerID: "subtitle", Document: graphicHTTPDoc(), Timing: domain.GraphicTimingV1{Version: 1, Timebase: 1000, DurationTick: 1700, EntryTick: 400, ExitTick: 300, MinimumHoldTick: 1000}, Anchor: domain.GraphicAnchorV1{Absolute: &domain.GraphicAbsoluteAnchorV1{Kind: "absolute", StartTick: 17}}}
	logoURL := "/api/v1/assets/" + logoAsset.ID + "/file"
	in.Document.Elements = append(in.Document.Elements, domain.DesignLayerV1{ID: "graphic-logo", Type: "image", X: 10, Y: 12, Width: 32, Height: 32, Opacity: 1, AssetID: &logoAsset.ID, URL: &logoURL})
	c := graphicHTTPCommand(f, domain.GraphicClipApplyCommandV1, in, map[string]int64{in.ClipID: 0, in.DesignEntityID: 0, f.project.TimelineID: int64(domain.Number(snap.Timeline, "revision"))}, []string{in.DesignEntityID}, []string{in.ClipID})
	graphicV6Save(t, "graphic-command.json", c)
	graphicHTTPPostCommand(t, f, c)
	original, e := f.store.CommandReceipt(ctx, f.actor, f.project.ID, f.project.BranchID, c.CommandID)
	if e != nil || original.State != "accepted" || original.Request == nil {
		t.Fatal("original atomic receipt", e)
	}
	commandRead := request(f.api, "GET", base+"/commands/"+c.CommandID+"/receipt"+query, nil, f.cookie, "")
	asRow(t, commandRead, 200)
	graphicV6Save(t, "graphic-command-receipt.json", commandRead.Body.Bytes())
	missingID := domain.ID()
	missingRead := request(f.api, "GET", base+"/commands/"+missingID+"/receipt"+query, nil, f.cookie, "")
	if asRow(t, missingRead, 200)["state"] != "not_found" {
		t.Fatal("original typed missing command receipt")
	}
	graphicV6Save(t, "graphic-command-not-found.json", missingRead.Body.Bytes())
	projectRead := request(f.api, "GET", base+query, nil, f.cookie, "")
	asRow(t, projectRead, 200)
	graphicV6Save(t, "project-snapshot.json", projectRead.Body.Bytes())
	for _, asset := range snap.Assets {
		id := domain.String(asset, "id")
		file := request(f.api, "GET", "/api/v1/assets/"+id+"/file", nil, f.cookie, "")
		if file.Code != 200 {
			t.Fatal("original browser fixture asset", file.Code)
		}
		graphicV6Save(t, "original-asset-"+id+".bin", file.Body.Bytes())
	}
	graphicV6Save(t, "original-asset-"+logoAsset.ID+".bin", logoBytes.Bytes())
	p := graphicV6Plan(t, f)
	graphicV6Save(t, "plan.json", p)
	before := domain.RenderDigest(programHTTPState(t, f))
	rid := domain.ID()
	response := request(f.api, "POST", base+"/render-preview/program-v6/prepare", domain.Row{"branchId": f.project.BranchID, "requestId": rid, "planDigest": p.PlanDigest}, f.cookie, f.csrf)
	if response.Code != 200 && response.Code != 202 {
		t.Fatal(response.Code, response.Body.String())
	}
	var preview domain.ProgramPreviewResponse
	_ = json.Unmarshal(response.Body.Bytes(), &preview)
	deadline := time.Now().Add(time.Minute)
	for preview.Status == "preparing" && time.Now().Before(deadline) {
		time.Sleep(25 * time.Millisecond)
		response = request(f.api, "GET", preview.StatusURL, nil, f.cookie, "")
		asRow(t, response, 200)
		_ = json.Unmarshal(response.Body.Bytes(), &preview)
	}
	if preview.Status != "ready" || preview.Proxy == nil || preview.SchemaVersion != 6 {
		t.Fatal("actual preview", preview)
	}
	graphicV6Save(t, "program-preview-ready.json", response.Body.Bytes())
	proxy := request(f.api, "GET", preview.Proxy.URL, nil, f.cookie, "")
	if proxy.Code != 200 {
		t.Fatal(proxy.Code)
	}
	if before != domain.RenderDigest(programHTTPState(t, f)) {
		t.Fatal("preview wrote original business data")
	}
	for _, version := range []string{"program", "program-v3", "program-v4", "program-v5"} {
		asRow(t, request(f.api, "GET", base+"/render-preview/"+version+"/requests/"+rid+query, nil, f.cookie, ""), 404)
	}
	submit := func(ff assetSearchHTTPFixture, plan domain.RenderPlanV6) string {
		t.Helper()
		id := domain.ID()
		body := domain.Row{"id": id, "schemaVersion": 6, "branchId": ff.project.BranchID, "expectedPlanDigest": plan.PlanDigest, "mode": "final", "width": 160, "height": 160}
		url := "/api/v1/projects/" + ff.project.ID + "/render"
		asRow(t, request(ff.api, "POST", url, body, ff.cookie, ff.csrf), 202)
		asRow(t, request(ff.api, "POST", url, body, ff.cookie, ff.csrf), 202)
		if e := audioJobDispatch(ctx, ff.store, tc); e != nil {
			t.Fatal(e)
		}
		if e := tc.GetWorkflow(ctx, "orafo-export-"+id, "").Get(ctx, nil); e != nil {
			t.Fatal("real V6 workflow", e)
		}
		receipt := asRow(t, request(ff.api, "GET", url+"/"+id, nil, ff.cookie, ""), 200)
		if receipt["status"] != "succeeded" || receipt["schemaVersion"] != float64(6) {
			t.Fatal(receipt)
		}
		graphicV6Save(t, "render-receipt-"+ff.project.ID+".json", receipt)
		return id
	}
	id := submit(f, p)
	receipt, e := f.store.RenderReceiptV6(ctx, f.actor, f.project.ID, id)
	if e != nil {
		t.Fatal(e)
	}
	final := request(f.api, "GET", domain.String(receipt, "url"), nil, f.cookie, "")
	if final.Code != 200 || !bytes.Equal(final.Body.Bytes(), proxy.Body.Bytes()) {
		t.Fatal("preview and published full bytes differ")
	}
	var count int
	if e = f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE correlation_id=$1 AND type='asset.import'`, "media-export:"+id).Scan(&count); e != nil || count != 1 {
		t.Fatal("publication registration count", e, count)
	}
	if e = (&media.Activities{Store: f.store, Assets: f.api.Assets}).FinalizeFailure(ctx, id, "failed", "late legacy finalizer"); e != nil {
		t.Fatal(e)
	}
	receipt, e = f.store.RenderReceiptV6(ctx, f.actor, f.project.ID, id)
	if e != nil || receipt["status"] != "succeeded" {
		t.Fatal("legacy finalizer rewrote V6", e)
	}
	// The source package must retain the accepted design even after a later edit.
	later := in.Document
	later.Elements = append([]domain.DesignLayerV1{}, in.Document.Elements...)
	changed := "后来的草稿"
	later.Elements[0].Text = &changed
	graphicHTTPPostCommand(t, f, graphicHTTPCommand(f, "entity.update", domain.Row{"id": in.DesignEntityID, "properties": later}, map[string]int64{in.DesignEntityID: 1}, []string{in.DesignEntityID}, nil))
	draft, delivery := domain.ID(), domain.ID()
	bindings := []domain.DeliveryBinding{{RequirementID: requirements[0].ID, Kind: "video", RenderID: id, Language: "中文"}, {RequirementID: requirements[1].ID, Kind: "source-project", RenderID: id, Language: "不适用"}}
	graphicHTTPPostCommand(t, f, graphicHTTPCommand(f, "delivery.saveDraft", domain.Row{"id": draft, "briefId": briefID, "bindings": bindings}, map[string]int64{draft: 0, briefID: 2}, nil, nil))
	current := asRow(t, request(f.api, "GET", base+"/delivery"+query, nil, f.cookie, ""), 200)
	if domain.DecodeRow(current["preflight"])["ready"] != true {
		t.Fatal("package not ready", current["preflight"])
	}
	graphicV6Save(t, "preflight.json", current)
	// A persisted report that omits a consumed design image cannot pass the
	// original fixed-package check, even when every ordinary media clip agrees.
	var originalReport []byte
	if e = f.store.Pool.QueryRow(ctx, `SELECT report FROM media_exports WHERE id=$1`, id).Scan(&originalReport); e != nil {
		t.Fatal(e)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE media_exports SET report=jsonb_set(report,'{assetIds}',(SELECT jsonb_agg(a) FROM jsonb_array_elements_text(report->'assetIds') a WHERE a<>$2)) WHERE id=$1`, id, logoAsset.ID); e != nil {
		t.Fatal(e)
	}
	badPreflight := asRow(t, request(f.api, "GET", base+"/delivery"+query, nil, f.cookie, ""), 200)
	if domain.DecodeRow(badPreflight["preflight"])["ready"] == true {
		t.Fatal("missing graphic image report passed fixed delivery")
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE media_exports SET report=$2 WHERE id=$1`, id, originalReport); e != nil {
		t.Fatal(e)
	}
	graphicV6Save(t, "missing-image-report-rejected.json", badPreflight)
	freeze := graphicHTTPCommand(f, "delivery.freeze", domain.Row{"id": delivery, "draftId": draft}, map[string]int64{f.project.ID: int64(domain.Number(current, "projectRevision")), draft: 1, briefID: 2}, nil, nil)
	asRow(t, request(f.api, "POST", base+"/delivery/freeze", httpLeaseCommand(t, f.api, f.cookie, f.csrf, freeze), f.cookie, f.csrf), 200)
	fixed := asRow(t, request(f.api, "GET", base+"/delivery/"+delivery+query, nil, f.cookie, ""), 200)
	round := domain.DecodeRow(fixed["round"])
	roundID := domain.String(round, "id")
	// Synthetic author declaration is test data, never a user listening approval.
	graphicHTTPPostCommand(t, f, graphicHTTPCommand(f, "review.decide", domain.Row{"roundId": roundID, "decision": "approved", "note": "Synthetic technical package regression only"}, map[string]int64{roundID: 1}, nil, nil))
	seal := graphicHTTPCommand(f, "delivery.seal", domain.Row{"id": domain.ID(), "deliveryRevisionId": delivery}, map[string]int64{delivery: 1, roundID: 2}, nil, nil)
	asRow(t, request(f.api, "POST", base+"/delivery/seal", httpLeaseCommand(t, f.api, f.cookie, f.csrf, seal), f.cookie, f.csrf), 200)
	download := request(f.api, "GET", base+"/delivery/"+delivery+"/download"+query, nil, f.cookie, "")
	if download.Code != 200 {
		t.Fatal("fixed download", download.Code, download.Body.String())
	}
	graphicV6Save(t, "fixed-package.zip", download.Body.Bytes())
	zr, e := zip.NewReader(bytes.NewReader(download.Body.Bytes()), int64(download.Body.Len()))
	if e != nil {
		t.Fatal(e)
	}
	for _, file := range zr.File {
		r, e := file.Open()
		if e != nil {
			t.Fatal(e)
		}
		_, e = io.Copy(io.Discard, r)
		r.Close()
		if e != nil {
			t.Fatal("ZIP CRC", e)
		}
	}
	files := deliveryFilesHTTP(domain.DecodeRow(fixed["delivery"])["files"])
	var source []byte
	for _, file := range files {
		if file.Kind == "source-project" {
			path, e := f.api.Assets.Resolve(ctx, f.actor, file.AssetID)
			if e != nil {
				t.Fatal(e)
			}
			source, e = os.ReadFile(path)
			if e != nil {
				t.Fatal(e)
			}
		}
	}
	if len(source) == 0 {
		t.Fatal("missing fixed source archive")
	}
	graphicV6Save(t, "source-project.zip", source)
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	part, _ := form.CreateFormFile("file", "graphic-source.zip")
	_, _ = part.Write(source)
	_ = form.Close()
	req := httptest.NewRequest("POST", "/api/v1/projects/import", &buf)
	req.AddCookie(f.cookie)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("X-CSRF-Token", f.csrf)
	req.Header.Set("Idempotency-Key", domain.ID())
	imported := httptest.NewRecorder()
	f.api.ServeHTTP(imported, req)
	asRow(t, imported, 201)
	var importedResult data.ImportResult
	if e = json.Unmarshal(imported.Body.Bytes(), &importedResult); e != nil {
		t.Fatal(e)
	}
	restored := f
	restored.project = importedResult.Project
	reopened, e := f.store.Snapshot(ctx, f.actor, restored.project.ID)
	if e != nil {
		t.Fatal(e)
	}
	var gr domain.Row
	var g *domain.GraphicClipV1
	for _, clip := range reopened.Clips {
		if clip["kind"] == "graphic" {
			gr = clip
			g, e = domain.GraphicClipFrom(clip["graphic"])
			if e != nil {
				t.Fatal(e)
			}
		}
	}
	if g == nil || *g.Design.Document.Elements[0].Text == changed {
		t.Fatal("source was not the original frozen design")
	}
	for _, asset := range reopened.Assets {
		file, e := f.api.Assets.Resolve(ctx, f.actor, domain.String(asset, "id"))
		if e != nil {
			t.Fatal(e)
		}
		b, e := os.ReadFile(file)
		if e != nil || data.Hash(string(b)) != domain.String(asset, "sha256") {
			t.Fatal("imported original bytes", e)
		}
	}
	title := "回开改稿"
	g.Design.Document.Elements[0].Text = &title
	edit := domain.GraphicClipApplyV1{Version: 1, ClipID: domain.String(gr, "id"), DesignEntityID: g.Design.EntityID, Title: "回开包装", TrackID: domain.String(gr, "trackId"), TitleLayerID: g.TitleLayerID, SubtitleLayerID: g.SubtitleLayerID, Document: g.Design.Document, Timing: g.Timing, Anchor: g.Anchor}
	graphicHTTPPostCommand(t, restored, graphicHTTPCommand(restored, domain.GraphicClipApplyCommandV1, edit, map[string]int64{edit.ClipID: 1, edit.DesignEntityID: 1, restored.project.TimelineID: 1}, []string{edit.DesignEntityID}, []string{edit.ClipID}))
	replan := graphicV6Plan(t, restored)
	second := submit(restored, replan)
	rerender, e := f.store.RenderReceiptV6(ctx, f.actor, restored.project.ID, second)
	if e != nil {
		t.Fatal(e)
	}
	bytes2 := request(f.api, "GET", domain.String(rerender, "url"), nil, f.cookie, "")
	if bytes2.Code != 200 || bytes.Equal(bytes2.Body.Bytes(), final.Body.Bytes()) {
		t.Fatal("reedit did not change exported media")
	}
	graphicV6Save(t, "preview.mp4", proxy.Body.Bytes())
	graphicV6Save(t, "published.mp4", final.Body.Bytes())
	graphicV6Save(t, "package.zip", download.Body.Bytes())
	graphicV6Save(t, "source.zip", source)
	graphicV6Save(t, "reedit.mp4", bytes2.Body.Bytes())
	graphicV6Save(t, "result.json", domain.Row{"namespace": namespace, "sourceProject": f.project.ID, "importedProject": restored.project.ID, "exportId": id, "reeditExportId": second, "sourcePlan": p.PlanDigest, "reeditPlan": replan.PlanDigest, "actualTemporal": true, "actualCanvas": true, "actualOriginalImport": true, "actualAssetImportCommands": count, "realProviderCalls": 0, "syntheticAuthorReview": true})
}
