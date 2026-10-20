package httpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"orafo/internal/artboard"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

type productRenderFixture struct {
	a               *harness.Activities
	store           *data.Store
	p               data.Principal
	project         domain.Project
	assets          *assets.Service
	product, design string
	scope           harness.Scope
	in              harness.ProductVisualRenderAdmissionV1
	identity        domain.ProductVisualDetailV1
	png             []byte
	s               *Server
	cookie          *http.Cookie
	csrf            string
}
type productMethodFixture struct {
	*productRenderFixture
	request harness.ProductVisualInvocationRequestV1
	calls   atomic.Int32
	prompt  string
}

func productHTTPJSON(v any) []byte { b, _ := json.Marshal(v); return b }
func productHTTPProductionFixture(t *testing.T) (*harness.Activities, *data.Store, data.Principal, domain.Project, *Server, *http.Cookie, string) {
	s, store := testAPI(t)
	setup := request(s, "POST", "/api/v1/auth/setup", domain.Row{"name": "product-http-test", "password": "synthetic-product-test-only"}, nil, "")
	ss := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := domain.String(ss, "csrfToken")
	p := data.Principal{WorkspaceID: domain.String(domain.DecodeRow(ss["workspace"]), "id"), UserID: domain.String(domain.DecodeRow(ss["user"]), "id"), Role: "owner"}
	pr := asRow(t, request(s, "POST", "/api/v1/projects", domain.Row{"name": "synthetic G04 HTTP", "kind": "blank"}, cookie, csrf), 201)
	var project domain.Project
	if e := json.Unmarshal(productHTTPJSON(pr), &project); e != nil {
		t.Fatal(e)
	}
	a := &harness.Activities{Repo: harness.NewRepository(store.Pool), Gateway: &gateway.Gateway{}, SpoolRoot: t.TempDir()}
	a.Authorize = func(ctx context.Context, ws, actor, project string) error {
		var role string
		e := store.Pool.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, ws, actor).Scan(&role)
		if e != nil {
			return e
		}
		if role != "owner" && role != "editor" {
			return domain.E("forbidden", "not editor")
		}
		return store.CheckProject(ctx, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	}
	return a, store, p, project, s, cookie, csrf
}

func (f *productRenderFixture) command(t *testing.T, kind string, payload domain.Row, revisions map[string]int64) domain.Result {
	t.Helper()
	r, e := f.store.Execute(context.Background(), f.p, domain.Command{CommandID: domain.ID(), SchemaVersion: 1, Type: kind, WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Scope: domain.Scope{EntityIDs: []string{f.product, f.design}}, ExpectedRevisions: revisions, Payload: productHTTPJSON(payload), CorrelationID: domain.ID()})
	if e != nil {
		t.Fatalf("%s: %v", kind, e)
	}
	return r
}

func newProductRenderFixture(t *testing.T) *productRenderFixture {
	t.Helper()
	dir := os.Getenv("ORAFO_ARTBOARD_RENDERER_DIR")
	if dir == "" {
		t.Skip("fixed Linux renderer and isolated PostgreSQL required")
	}
	a, store, p, project, api, cookie, csrf := productHTTPProductionFixture(t)
	assetStore := api.Assets
	a.ConfigureProductVisualLocal(store, assetStore, artboard.Renderer{NodePath: "/usr/local/bin/node", Directory: dir})
	f := &productRenderFixture{s: api, cookie: cookie, csrf: csrf, a: a, store: store, p: p, project: project, assets: assetStore, product: domain.ID(), design: domain.ID()}
	f.scope = harness.Scope{WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: p.UserID, ObjectIDs: []string{f.design}}
	f.command(t, "entity.create", domain.Row{"id": f.product, "type": "product", "title": "固定商品", "content": "不得向渲染器推断新事实"}, nil)
	i := image.NewNRGBA(image.Rect(0, 0, 18, 12))
	for y := 0; y < 12; y++ {
		for x := 0; x < 18; x++ {
			i.SetNRGBA(x, y, color.NRGBA{uint8(x * 10), uint8(y * 10), 90, 255})
		}
	}
	var encoded bytes.Buffer
	if e := png.Encode(&encoded, i); e != nil {
		t.Fatal(e)
	}
	f.png = encoded.Bytes()
	asset, take, e := assetStore.Register(context.Background(), p, project.ID, f.product, "product.png", "image/png", bytes.NewReader(f.png))
	if e != nil {
		t.Fatal(e)
	}
	detailID := domain.ID()
	fields := map[string]domain.DetailValue{}
	for _, field := range domain.DetailFields("product", "identity") {
		fields[field.Key] = domain.DetailValue{Knowledge: "unknown"}
	}
	fields["capacity"] = domain.DetailValue{Knowledge: "known", Value: "350 mL"}
	f.command(t, "entityDetails.save", domain.Row{"id": detailID, "entityId": f.product, "kind": "identity", "body": domain.DetailBody{SchemaVersion: 1, Name: "作者商品资料", Fields: fields, SourceNature: "recorded", SourceNote: "逐项依据原件", SourceTakeID: take.ID}}, nil)
	var version, hash string
	var revision int64
	if e = store.Pool.QueryRow(context.Background(), `SELECT d.revision,v.id::text,v.content_hash FROM entity_detail_documents d JOIN entity_detail_versions v ON v.id=d.draft_version_id WHERE d.id=$1`, detailID).Scan(&revision, &version, &hash); e != nil {
		t.Fatal(e)
	}
	f.command(t, "entityDetails.confirm", domain.Row{"id": detailID, "versionId": version}, map[string]int64{detailID: revision})
	f.identity = domain.ProductVisualDetailV1{DocumentID: detailID, VersionID: version, ContentHash: hash}
	var productRevision, takeRevision int64
	if e = store.Pool.QueryRow(context.Background(), `SELECT e.revision,t.revision FROM creative_entities e JOIN takes t ON t.entity_id=e.id WHERE e.id=$1 AND t.id=$2`, f.product, take.ID).Scan(&productRevision, &takeRevision); e != nil {
		t.Fatal(e)
	}
	selection := domain.ProductVisualSourceSelectionV1{SchemaVersion: 1, BranchID: project.BranchID, Product: domain.ProductVisualEntityV1{EntityID: f.product, Revision: productRevision}, Identity: f.identity, Original: domain.ProductVisualOriginalV1{TakeID: take.ID, TakeRevision: takeRevision, AssetID: asset.ID, SHA256: asset.SHA256}}
	input := domain.ProductVisualInputV1{SchemaVersion: 1, Source: selection, Purpose: "本地固定画板", Directions: []domain.ProductVisualDirectionV1{{ID: domain.ID(), Title: "留白", Background: "仅白色背景", BackgroundLighting: "均匀"}}, Outputs: []string{"square"}, Placement: domain.ProductVisualPlacementV1{Mode: "intact-rectangle", Scale: "one-to-one", Protection: []string{"shape"}}, Copy: []domain.ProductVisualCopyV1{}, Budget: domain.ProductVisualBudgetV1{MaxDurationSeconds: 900}}
	productLayer := domain.ID()
	f.command(t, "entity.create", domain.Row{"id": f.design, "type": "design", "title": "固定图层", "properties": domain.Row{"width": 1080, "height": 1080, "background": "#fff", "elements": []domain.Row{{"id": productLayer, "type": "image", "assetId": asset.ID, "url": "/api/v1/assets/" + asset.ID + "/file", "x": 10, "y": 10, "width": 18, "height": 12, "opacity": 1, "rotation": 0}}}}, nil)
	source, e := store.PreviewProductVisualSource(context.Background(), p, project.ID, selection, assetStore.VerifyProductVisualAsset)
	if e != nil {
		t.Fatal(e)
	}
	plan, e := domain.CompileProductVisualPlanV1(source, input)
	if e != nil {
		t.Fatal(e)
	}
	profile, e := a.ProductVisualLocal.Renderer.Profile(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	f.in = harness.ProductVisualRenderAdmissionV1{PlanID: domain.ID(), Design: domain.ProductVisualEntityV1{EntityID: f.design, Revision: 1}, Input: input, ExpectedSourceDigest: source.Digest, ExpectedPlanDigest: plan.Digest, OutputSize: "square", ProductLayerID: productLayer, ProfileDigest: profile.Digest}
	a.Sink = func(ctx context.Context, run harness.Run, op string, file gateway.Artifact) (string, error) {
		actor := data.Principal{WorkspaceID: run.Scope.WorkspaceID, UserID: run.Scope.ActorID}
		if e := store.Pool.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, actor.WorkspaceID, actor.UserID).Scan(&actor.Role); e != nil {
			return "", e
		}
		_, take, e := assetStore.RegisterOperationInBranchWithProvenance(ctx, actor, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ObjectIDs[0], op, file.Name, file.MIME, bytes.NewReader(file.Data), domain.Row(file.Provenance))
		return "take:" + take.ID, e
	}
	return f
}

func (f *productRenderFixture) execute(t *testing.T, plan harness.ProductionPlan) (harness.ProductionTick, error) {
	t.Helper()
	task := plan.Tasks[0]
	return f.a.ProductionExecuteLocal(context.Background(), harness.ProductionDispatch{TaskID: task.ID, RunID: task.RunID, Generation: task.Generation})
}

func productRenderWire(t *testing.T, name string, value any) {
	t.Helper()
	dir := os.Getenv("ORAFO_PRODUCT_RENDER_WIRE_DIR")
	if dir == "" {
		return
	}
	dir = filepath.Join(dir, t.Name())
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	b, e := json.MarshalIndent(value, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, name+".json"), append(b, '\n'), 0600); e != nil {
		t.Fatal(e)
	}
}

func newProductMethodFixture(t *testing.T) *productMethodFixture {
	t.Helper()
	f := &productMethodFixture{productRenderFixture: newProductRenderFixture(t)}
	var encoded bytes.Buffer
	img := image.NewNRGBA(image.Rect(0, 0, 1024, 1024))
	for y := 0; y < 1024; y++ {
		for x := 0; x < 1024; x++ {
			img.SetNRGBA(x, y, color.NRGBA{224, 220, 210, 255})
		}
	}
	if e := png.Encode(&encoded, img); e != nil {
		t.Fatal(e)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		var body map[string]any
		if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
			t.Error(e)
		}
		prompt, _ := body["prompt"].(string)
		f.prompt = prompt
		json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"b64_json": base64.StdEncoding.EncodeToString(encoded.Bytes())}}})
	}))
	t.Cleanup(server.Close)
	f.a.Gateway = &gateway.Gateway{Image: gateway.Channel{Endpoint: server.URL, Model: "local-image-fixture", APIKey: "synthetic-only", AllowHTTP: true}, Client: server.Client()}
	saved, e := harness.ResolveSkill("orafo.product-visual@1.0.0")
	if e != nil || saved.DomainExecution.ProductVisual.RendererProfileDigest != f.in.ProfileDigest {
		t.Fatal("actual builtin profile", e)
	}
	var installed harness.MethodInstallReceipt
	installID := domain.ID()
	for _, kind := range []string{"install.add", "install.enable"} {
		pr, e := f.a.Repo.MethodInstallPreview(context.Background(), f.scope, kind, installID, saved.ID+"@"+saved.Version, f.a.Gateway)
		if e != nil || !pr.Ready {
			t.Fatal(pr, e)
		}
		installed, e = f.a.Repo.ExecuteMethodInstall(context.Background(), f.scope, harness.MethodInstallCommand{ID: domain.ID(), ProjectID: f.project.ID, InstallID: installID, Kind: kind, TargetRef: saved.ID + "@" + saved.Version, ExpectedRevision: pr.ExpectedRevision, PreviewDigest: pr.Digest}, f.a.Gateway)
		if e != nil {
			t.Fatal(e)
		}
	}
	f.s.DomainMethods = harness.NewService(f.store.Pool, nil, f.a.Gateway)
	f.s.DomainMethods.Repo = f.a.Repo
	f.s.ProductVisualMethods = f.a.ProductVisualLocal
	f.s.ProductVisualMethods.SourceArchiveBuilder = f.s.buildArchiveFile
	input := f.in.Input
	input.Purpose = "author <>& 中文\n完整请求"
	input.Budget.MaxRedoImages = 1
	f.request = harness.ProductVisualInvocationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: f.project.BranchID, SkillRef: saved.ID + "@" + saved.Version, MethodSelection: harness.MethodSelection{InstallID: installed.InstallID, ExpectedRevision: installed.Revision, DependencyLockID: installed.DependencyLockID}, Input: input}
	return f
}

func (f *productMethodFixture) admitMethod(t *testing.T) harness.ProductVisualInvocationReceiptV1 {
	t.Helper()
	ctx := context.Background()
	v, e := f.a.ProductVisualLocal.PreviewProductVisualInvocation(ctx, f.scope, f.request, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	out, e := f.a.ProductVisualLocal.CreateProductVisualInvocation(ctx, f.scope, harness.CreateProductVisualInvocationV1{Request: f.request, ExpectedPreviewDigest: v.Digest}, f.a.Gateway)
	if e != nil || out.State != "accepted" {
		t.Fatal(out, e)
	}
	return out
}

func (f *productMethodFixture) background(t *testing.T, admitted harness.ProductVisualInvocationReceiptV1) harness.ProductVisualBackgroundRequestV1 {
	t.Helper()
	var revision int64
	if e := f.store.Pool.QueryRow(context.Background(), `SELECT revision FROM product_visual_method_invocations WHERE invocation_id=$1`, f.request.InvocationID).Scan(&revision); e != nil {
		t.Fatal(e)
	}
	return harness.ProductVisualBackgroundRequestV1{Action: domain.ProductVisualActionV1{InvocationID: f.request.InvocationID, MessageID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: revision, SourceDigest: admitted.Preview.Source.Digest, PlanDigest: admitted.Preview.Plan.Digest}, SessionID: domain.ID(), DirectionID: f.request.Input.Directions[0].ID, Generation: 1}
}

func (f *productMethodFixture) selectedBackground(t *testing.T) (harness.ProductVisualInvocationReceiptV1, domain.ProductVisualCandidateV1) {
	t.Helper()
	ctx := context.Background()
	admitted := f.admitMethod(t)
	r := f.background(t, admitted)
	preview, e := f.a.ProductVisualLocal.PreviewProductVisualBackground(ctx, f.scope, r, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	accepted, e := f.a.ProductVisualLocal.CreateProductVisualBackground(ctx, f.scope, harness.CreateProductVisualBackgroundV1{Request: r, ExpectedPreviewDigest: preview.Digest}, f.a.Gateway)
	if e != nil || accepted.State != "accepted" {
		t.Fatal(e, accepted.State)
	}
	tick, e := f.a.ProductionReconcile(ctx, harness.ProductionTickInput{PlanID: f.request.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(e, tick)
	}
	if _, e = f.a.Repo.Transition(ctx, preview.Selection.RunID, harness.Running, ""); e != nil {
		t.Fatal(e)
	}
	step, e := f.a.ExecuteStep(ctx, harness.StepInput{RunID: preview.Selection.RunID, Step: 1})
	if e != nil || step.Outcome != "completed" {
		t.Fatal(e, step)
	}
	if _, e = f.a.Repo.Transition(ctx, preview.Selection.RunID, harness.Succeeded, ""); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	var raw []byte
	var pin domain.ProductVisualCandidateV1
	if e = f.store.Pool.QueryRow(ctx, `SELECT candidate FROM product_visual_method_backgrounds WHERE run_id=$1`, preview.Selection.RunID).Scan(&raw); e != nil || json.Unmarshal(raw, &pin) != nil {
		t.Fatal(e)
	}
	r = f.background(t, admitted)
	selected, e := f.store.DecideProductVisualBackground(ctx, f.p, f.project.ID, domain.ProductVisualBackgroundActionV1{Action: r.Action, Kind: "background.select", Candidate: pin, Reason: "查看实际图像后选定背景"}, f.assets.VerifyProductVisualAsset)
	if e != nil || selected.State != "accepted" {
		t.Fatal(e, selected)
	}
	return admitted, pin
}

func (f *productMethodFixture) designRequest(t *testing.T, admitted harness.ProductVisualInvocationReceiptV1, pin domain.ProductVisualCandidateV1, size string) domain.ProductVisualDesignRequestV1 {
	t.Helper()
	w, h := 1080, 1080
	if size == "portrait" {
		h = 1350
	}
	if size == "landscape" {
		w = 1920
		h = 1080
	}
	bg := float64(w)
	if h > w {
		bg = float64(h)
	}
	return domain.ProductVisualDesignRequestV1{Action: f.background(t, admitted).Action, Kind: "design.create", OutputSize: size, Reason: "明确排列原件和选定背景 <>& 中文\n不更改商品照片", Properties: &domain.ProductVisualDesignPropertiesV1{Width: w, Height: h, Background: "#ffffff", Elements: []domain.ProductVisualDesignLayerV1{
		{ID: domain.ProductVisualDerivedID(f.request.InvocationID, "background-layer", size), Type: "image", AssetID: pin.AssetID, X: 0, Y: 0, Width: bg, Height: bg, Opacity: 1},
		{ID: domain.ProductVisualDerivedID(f.request.InvocationID, "product-layer", size), Type: "image", AssetID: f.in.Input.Source.Original.AssetID, X: 20, Y: 20, Width: 18, Height: 12, Opacity: 1},
	}}}
}

func (f *productMethodFixture) previewDesign(t *testing.T, r domain.ProductVisualDesignRequestV1) domain.ProductVisualDesignPlanV1 {
	t.Helper()
	v, e := f.a.ProductVisualLocal.PreviewProductVisualDesign(context.Background(), f.scope, r)
	if e != nil {
		t.Fatal(e)
	}
	return v
}

func (f *productMethodFixture) applyDesign(t *testing.T, v domain.ProductVisualDesignPlanV1) data.ProductVisualDesignReceiptV1 {
	t.Helper()
	r, e := f.a.ProductVisualLocal.ExecuteProductVisualDesign(context.Background(), f.scope, data.ExecuteProductVisualDesignV1{Plan: v, EditLeases: []domain.EditLeaseProof{}})
	if e != nil || r.State != "applied" {
		t.Fatal(e, r.State, r.Code)
	}
	return r
}

func (f *productMethodFixture) confirmNoPackagingText(t *testing.T) {
	t.Helper()
	id := domain.ID()
	fields := map[string]domain.DetailValue{}
	for _, field := range domain.DetailFields("product", "productVariant") {
		fields[field.Key] = domain.DetailValue{Knowledge: "unknown"}
	}
	fields["packagingText"] = domain.DetailValue{Knowledge: "none"}
	f.command(t, "entityDetails.save", domain.Row{"id": id, "entityId": f.product, "kind": "productVariant", "body": domain.DetailBody{SchemaVersion: 1, Name: "合成原件检查", Fields: fields, SourceNature: "recorded", SourceNote: "本地合成像素没有包装文字，仅用于测试", SourceTakeID: f.request.Input.Source.Original.TakeID}}, nil)
	var version, hash string
	var rev int64
	if e := f.store.Pool.QueryRow(context.Background(), `SELECT d.revision,v.id::text,v.content_hash FROM entity_detail_documents d JOIN entity_detail_versions v ON v.id=d.draft_version_id WHERE d.id=$1`, id).Scan(&rev, &version, &hash); e != nil {
		t.Fatal(e)
	}
	f.command(t, "entityDetails.confirm", domain.Row{"id": id, "versionId": version}, map[string]int64{id: rev})
	f.request.Input.Source.Variant = &domain.ProductVisualDetailV1{DocumentID: id, VersionID: version, ContentHash: hash}
	if e := f.store.Pool.QueryRow(context.Background(), `SELECT revision FROM creative_entities WHERE id=$1`, f.product).Scan(&f.request.Input.Source.Product.Revision); e != nil {
		t.Fatal(e)
	}
}

func (f *productMethodFixture) renderRequest(t *testing.T, admitted harness.ProductVisualInvocationReceiptV1, design domain.ProductVisualDesignPlanV1) harness.ProductVisualMethodRenderRequestV1 {
	t.Helper()
	return harness.ProductVisualMethodRenderRequestV1{Action: f.background(t, admitted).Action, OutputSize: design.Request.OutputSize, Design: domain.ProductVisualEntityV1{EntityID: design.DesignID, Revision: 1}}
}

func (f *productMethodFixture) acceptRender(t *testing.T, r harness.ProductVisualMethodRenderRequestV1) harness.ProductVisualMethodRenderReceiptV1 {
	t.Helper()
	s := f.a.ProductVisualLocal
	ctx := context.Background()
	v, e := s.PreviewProductVisualMethodRender(ctx, f.scope, r)
	if e != nil {
		t.Fatal(e)
	}
	accepted, e := s.CreateProductVisualMethodRender(ctx, f.scope, harness.CreateProductVisualMethodRenderV1{Request: r, ExpectedPreviewDigest: v.Digest})
	if e != nil || accepted.State != "accepted" {
		t.Fatal(e, accepted.State, accepted.Code)
	}
	return accepted
}

func (f *productMethodFixture) reviewRequest(t *testing.T, admitted harness.ProductVisualInvocationReceiptV1, pin domain.ProductVisualOutputPinV1) domain.ProductVisualReviewRequestV1 {
	t.Helper()
	action := f.background(t, admitted).Action
	review := domain.ProductVisualReviewV1{SchemaVersion: 1, ID: domain.ProductVisualDerivedID(action.MessageID, "review", "output"), ReviewerID: f.p.UserID, Output: pin, Decision: "accepted", ComparedOriginal: true, Checks: []domain.ProductVisualHumanCheckV1{}}
	for _, required := range domain.ProductVisualRequiredChecksV1(admitted.Preview.Source, admitted.Preview.Plan) {
		c := domain.ProductVisualHumanCheckV1{Key: required.Key, State: "pass", Visibility: "visible", Reason: "合成测试明确填写的核对，不是自动质量通过"}
		switch required.Basis {
		case "confirmed-author-fact":
			c.State = "not_applicable"
			c.Visibility = "not_visual"
			c.Reason = "资料容量不是图像能够证明的事实"
		case "confirmed-packaging-fact":
			c.State = "not_applicable"
			c.Visibility = "not_visible"
			c.Reason = "已明确原合成图无包装文字"
		case "no-copy", "no-brand":
			c.State = "not_applicable"
			c.Visibility = "not_visual"
			c.Reason = "本计划未选择此项"
		}
		review.Checks = append(review.Checks, c)
	}
	return domain.ProductVisualReviewRequestV1{Action: action, Review: review}
}
