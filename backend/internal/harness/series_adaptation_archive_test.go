package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"orafo/internal/artboard"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/media"
)

type seriesCountingRenderer struct {
	renderer artboard.Renderer
	calls    int
}

func (r *seriesCountingRenderer) Profile(ctx context.Context) (artboard.Profile, error) {
	return r.renderer.Profile(ctx)
}
func (r *seriesCountingRenderer) Render(ctx context.Context, in artboard.Request) (artboard.Result, error) {
	r.calls++
	return r.renderer.Render(ctx, in)
}

func TestSeriesAdaptationPGActualImporterEditAndCanvasRoundtrip(t *testing.T) {
	dir := os.Getenv("ORAFO_ARTBOARD_RENDERER_DIR")
	if dir == "" {
		t.Skip("fixed Canvas runtime required")
	}
	ctx := context.Background()
	renderer := artboard.Renderer{NodePath: "/usr/local/bin/node", Directory: dir}
	profile, e := renderer.Profile(ctx)
	if e != nil {
		t.Fatal(e)
	}
	f, in := seriesAdaptationPGFixture(t)
	f.a.Repo.SeriesFontVerifier = func(_ context.Context, id string) (domain.SeriesFontProofV1, error) {
		for _, font := range profile.Fonts {
			if font.ID == id {
				return domain.SeriesFontProofV1{FontID: id, SHA256: font.SHA256}, nil
			}
		}
		return domain.SeriesFontProofV1{}, domain.E("font_missing", "not in actual profile")
	}
	img := image.NewNRGBA(image.Rect(0, 0, 32, 24))
	for y := 0; y < 24; y++ {
		for x := 0; x < 32; x++ {
			img.SetNRGBA(x, y, color.NRGBA{uint8(30 + x*4), uint8(20 + y*5), 90, 255})
		}
	}
	var encoded bytes.Buffer
	if e = png.Encode(&encoded, img); e != nil {
		t.Fatal(e)
	}
	raw := encoded.Bytes()
	assetID := domain.ID()
	hash := domain.ScriptHash(string(raw))
	if _, e = f.s.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key,width,height) VALUES($1,$2,$3,'original.png','image/png',$4,$5,'series-local-test',32,24)`, assetID, f.p.WorkspaceID, f.project.ID, len(raw), hash); e != nil {
		t.Fatal(e)
	}
	f.a.Repo.SeriesAssetVerifier = func(_ context.Context, _ data.Principal, pin domain.SeriesAssetPinV1) (domain.SeriesAssetProofV1, error) {
		if pin.SHA256 != hash || pin.Size != int64(len(raw)) {
			return domain.SeriesAssetProofV1{}, domain.E("changed", "actual test bytes differ")
		}
		return domain.SeriesAssetProofV1{AssetSHA256: hash, Size: int64(len(raw)), Streams: []domain.RenderStream{}, Image: &domain.RenderImage{Format: "png", Static: true, Width: 32, Height: 24, Orientation: 1}}, nil
	}
	var props []byte
	if e = f.s.Pool.QueryRow(ctx, `SELECT properties FROM creative_entities WHERE id=$1`, in.Input.Source.Design.EntityID).Scan(&props); e != nil {
		t.Fatal(e)
	}
	var board domain.SeriesDesignDocumentV1
	if e = json.Unmarshal(props, &board); e != nil {
		t.Fatal(e)
	}
	board.Elements[0].Text = "作者原件，明确排版"
	board.Elements[0].Height = 100
	board.Elements[0].FontFamily = profile.Fonts[0].ID
	board.Elements = append(board.Elements, domain.SeriesDesignLayerV1{ID: domain.ID(), Type: "image", X: 40, Y: 180, Width: 320, Height: 240, Opacity: 1, AssetID: assetID})
	if _, e = f.s.Pool.Exec(ctx, `UPDATE creative_entities SET properties=$2 WHERE id=$1`, in.Input.Source.Design.EntityID, marshal(board)); e != nil {
		t.Fatal(e)
	}
	in.Input.Source.Design.DocumentSHA256, e = domain.SeriesDesignDocumentDigestV1(board)
	if e != nil {
		t.Fatal(e)
	}
	preview, e := f.a.Repo.PreviewSeriesAdaptationInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.CreateSeriesAdaptationInvocation(ctx, f.scope, CreateSeriesAdaptationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}, f.a.Gateway); e != nil {
		t.Fatal(e)
	}
	v, e := f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	v = seriesMatrixTest(t, f, v, []domain.SeriesProtectionV1{})
	draft := seriesTestDraft(v, 0)
	a := seriesTestAction(v, "variant-save")
	a.VariantKey = draft.VariantKey
	a.ExpectedVariantRevision = v.Variants[0].Revision
	a.Draft = &draft
	v = seriesApplyTest(t, f, a)
	a = seriesTestAction(v, "variant-confirm")
	a.VariantKey = draft.VariantKey
	a.ExpectedVariantRevision = v.Variants[0].Revision
	a.ExpectedDraftDigest = v.Variants[0].Check.PlanDigest
	v = seriesApplyTest(t, f, a)
	load := func(_ context.Context, pin domain.SeriesAssetPinV1) ([]byte, error) {
		if pin.SHA256 != hash || pin.Size != int64(len(raw)) {
			return nil, domain.E("changed", "actual bytes differ")
		}
		return raw, nil
	}
	local := SeriesLocal{Repo: f.a.Repo, Renderer: renderer, LoadImage: load}
	renderRequest := SeriesBoardRenderRequestV1{SchemaVersion: 1, InvocationID: in.InvocationID, OperationID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: v.Revision, VariantKey: v.Variants[0].Key, ExpectedVariantRevision: v.Variants[0].Revision, ExpectedPlanDigest: v.Variants[0].AcceptedPlanDigest, Generation: 1}
	checked, e := local.PreviewSeriesBoardRender(ctx, f.scope, renderRequest)
	if e != nil || validateSeriesBoardRenderPreview(checked) != nil {
		t.Fatal("actual readonly render preview", e)
	}
	again, e := local.PreviewSeriesBoardRender(ctx, f.scope, renderRequest)
	if e != nil || !bytes.Equal(marshal(checked), marshal(again)) {
		t.Fatal("same original render preview changed", e)
	}
	stale := renderRequest
	stale.ExpectedVariantRevision++
	if _, e = local.PreviewSeriesBoardRender(ctx, f.scope, stale); e == nil {
		t.Fatal("unreviewed variant revision became renderable")
	}
	local.LoadImage = func(context.Context, domain.SeriesAssetPinV1) ([]byte, error) {
		return []byte("wrong original bytes"), nil
	}
	if _, e = local.PreviewSeriesBoardRender(ctx, f.scope, renderRequest); e == nil {
		t.Fatal("metadata alone admitted replaced original")
	}
	local.LoadImage = load
	var rendered, budgeted int
	if e = f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM series_adaptation_generations WHERE invocation_id=$1),COALESCE((spent->>'boardRenders')::integer,0) FROM series_adaptation_invocations WHERE invocation_id=$1`, in.InvocationID).Scan(&rendered, &budgeted); e != nil || rendered != 0 || budgeted != 0 {
		t.Fatal("readonly preview consumed a generation or render budget", e)
	}
	render := func(plan domain.SeriesAdaptationInitialPlanV1, d domain.SeriesVariantDraftV1) []byte {
		t.Helper()
		compiled, e := media.CompileSeriesBoardV1(ctx, plan, []domain.SeriesProtectionV1{}, d, domain.ID(), profile, nil, load)
		if e != nil {
			t.Fatal(e)
		}
		actual, e := renderer.Render(ctx, compiled.Request)
		if e != nil {
			t.Fatal(e)
		}
		return actual.PNG
	}
	beforePNG := render(v.Plan, draft)
	before, e := f.s.Snapshot(ctx, f.p, f.project.ID)
	if e != nil {
		t.Fatal(e)
	}
	beforeRaw := marshal(before)
	source, audit, e := data.BuildSeriesBoardSourceProjectV1(v.Plan, v.Workspace.Protections, draft, v.Plan.Master.Assets)
	if e != nil {
		t.Fatal(e)
	}
	sourceRaw := marshal(source)
	var readBack domain.Snapshot
	if e = json.Unmarshal(sourceRaw, &readBack); e != nil {
		t.Fatal(e)
	}
	prepared := map[string]domain.Row{assetID: {"name": "original.png", "mime_type": "image/png", "size": int64(len(raw)), "sha256": hash, "storage_key": "series-local-test", "width": 32, "height": 24, "metadata": domain.Row{}}}
	imported, e := f.s.ImportProject(ctx, f.p, domain.ID(), domain.ScriptHash(string(sourceRaw)), "实际可编辑适配源工程", readBack, prepared, marshal(audit))
	if e != nil {
		t.Fatal(e)
	}
	snap, e := f.s.Snapshot(ctx, f.p, imported.Project.ID)
	if e != nil {
		t.Fatal(e)
	}
	if len(snap.Entities) != 1 || len(snap.Assets) != 1 || len(snap.Takes) != 0 || len(snap.Clips) != 0 {
		t.Fatal("import changed graph membership")
	}
	compileImported := func(snap domain.Snapshot) (domain.SeriesAdaptationInitialPlanV1, domain.SeriesVariantDraftV1) {
		t.Helper()
		var current domain.SeriesDesignDocumentV1
		if e = json.Unmarshal(marshal(snap.Entities[0]["properties"]), &current); e != nil {
			t.Fatal(e)
		}
		digest, e := domain.SeriesDesignDocumentDigestV1(current)
		if e != nil {
			t.Fatal(e)
		}
		selection := domain.SeriesMasterSelectionV1{Kind: "design", Design: &domain.SeriesDesignSelectionV1{EntityID: domain.String(snap.Entities[0], "id"), Revision: int64(domain.Number(snap.Entities[0], "revision")), DocumentSHA256: digest}}
		context := data.WithSeriesSourceVerifiersV1(ctx, f.a.Repo.SeriesAssetVerifier, f.a.Repo.SeriesFontVerifier)
		master, e := f.s.SeriesMasterPreview(context, f.p, snap.Project.ID, snap.Project.BranchID, selection)
		if e != nil {
			t.Fatal(e)
		}
		input := v.Plan.Input
		input.Source = selection
		input.Variants = []domain.SeriesVariantSpecV1{v.Variants[0].Spec}
		plan, e := domain.CompileSeriesAdaptationInitialPlanV1(domain.ID(), input, master, 1)
		if e != nil {
			t.Fatal(e)
		}
		view := SeriesAdaptationInvocationV1{Plan: plan, Variants: []SeriesAdaptationVariantV1{{Spec: input.Variants[0]}}}
		d := seriesTestDraft(view, 0)
		return plan, d
	}
	restoredPlan, restoredDraft := compileImported(snap)
	restoredPNG := render(restoredPlan, restoredDraft)
	if !bytes.Equal(beforePNG, restoredPNG) {
		t.Fatal("real imported project cannot reproduce the original PNG")
	}
	entity := snap.Entities[0]
	changed := *restoredDraft.Board
	changed.Elements = append([]domain.SeriesDesignLayerV1{}, changed.Elements...)
	changed.Elements[0].Text = "导入后通过原命令修改文字"
	command := domain.Command{CommandID: domain.ID(), Type: "entity.update", SchemaVersion: 1, WorkspaceID: f.p.WorkspaceID, ProjectID: snap.Project.ID, BranchID: snap.Project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Scope: domain.Scope{EntityIDs: []string{domain.String(entity, "id")}}, ExpectedRevisions: map[string]int64{domain.String(entity, "id"): int64(domain.Number(entity, "revision"))}, Payload: marshal(domain.Row{"id": domain.String(entity, "id"), "properties": changed}), CorrelationID: domain.ID()}
	if _, e = f.s.Execute(ctx, f.p, command); e != nil {
		t.Fatal(e)
	}
	snap, e = f.s.Snapshot(ctx, f.p, imported.Project.ID)
	if e != nil {
		t.Fatal(e)
	}
	editedPlan, editedDraft := compileImported(snap)
	editedPNG := render(editedPlan, editedDraft)
	if bytes.Equal(beforePNG, editedPNG) {
		t.Fatal("real saved edit did not change actual PNG")
	}
	after, e := f.s.Snapshot(ctx, f.p, f.project.ID)
	if e != nil || !bytes.Equal(beforeRaw, marshal(after)) {
		t.Fatal("import/edit touched original master", e)
	}
	if f.calls.Load() != 0 {
		t.Fatal("local importer/render called provider")
	}
	// Enter the same original Production workflow using a real output-create
	// command. A lost asset-registration reply reuses the exact saved PNG.
	step := domain.SeriesStepRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, OperationID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: v.Revision, VariantKey: v.Variants[0].Key, ExpectedVariantRevision: v.Variants[0].Revision, ExpectedPlanDigest: v.Variants[0].AcceptedPlanDigest, Kind: "output-create"}
	stepPlan, e := f.s.PreviewSeriesAdaptationStep(f.a.Repo.seriesSourceContext(ctx), f.p, f.project.ID, step)
	if e != nil {
		t.Fatal(e)
	}
	stepReceipt, e := f.s.ExecuteSeriesAdaptationStep(f.a.Repo.seriesSourceContext(ctx), f.p, f.project.ID, domain.SeriesExecuteStepV1{Plan: stepPlan})
	if e != nil || stepReceipt.State != "applied" {
		t.Fatal(stepReceipt, e)
	}
	v, e = f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	renderRequest.ExpectedRevision = v.Revision
	checked, e = local.PreviewSeriesBoardRender(ctx, f.scope, renderRequest)
	if e != nil {
		t.Fatal(e)
	}
	admission, e := local.CreateSeriesBoardRender(ctx, f.scope, CreateSeriesBoardRenderV1{Preview: checked})
	if e != nil || admission.State != "applied" {
		t.Fatal(admission, e)
	}
	read, e := f.a.Repo.SeriesBoardRenderReceipt(ctx, f.scope, v.InvocationID, renderRequest.OperationID)
	if e != nil || !reflect.DeepEqual(admission, read) {
		t.Fatal("original render GET differed", e)
	}
	replayed, e := local.CreateSeriesBoardRender(ctx, f.scope, CreateSeriesBoardRenderV1{Preview: checked})
	if e != nil || !reflect.DeepEqual(admission, replayed) {
		t.Fatal("same render request changed", e)
	}
	counting := &seriesCountingRenderer{renderer: renderer}
	local.Renderer = counting
	f.a.SeriesLocal = &local
	f.a.SpoolRoot = t.TempDir()
	files := &assets.Service{Store: f.s, Root: t.TempDir()}
	lostReply := true
	f.a.Sink = func(c context.Context, run Run, op string, file gateway.Artifact) (string, error) {
		_, take, e := files.RegisterOperationInBranchWithProvenance(c, f.p, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ObjectIDs[0], op, file.Name, file.MIME, bytes.NewReader(file.Data), domain.Row(file.Provenance))
		if e == nil && lostReply {
			lostReply = false
			return "", errors.New("synthetic transport loss after actual asset commit")
		}
		return "take:" + take.ID, e
	}
	f.a.LoadAsset = func(c context.Context, s Scope, id string) ([]byte, error) {
		p, e := files.Resolve(c, f.p, id)
		if e != nil {
			return nil, e
		}
		return os.ReadFile(p)
	}
	seriesControlTest(t, f, v.InvocationID, "pause", "")
	paused, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(paused.Dispatch) != 0 {
		t.Fatal("paused parent dispatched original pending render", e)
	}
	seriesControlTest(t, f, v.InvocationID, "resume", "")
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal("original Production did not dispatch exactly once", tick, e)
	}
	dispatch := tick.Dispatch[0]
	if _, e = f.a.ProductionExecuteLocal(ctx, dispatch); e == nil {
		t.Fatal("lost storage response was not retained")
	}
	if e = f.a.ProductionChildFailed(ctx, dispatch); e != nil {
		t.Fatal(e)
	}
	unknown, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(unknown.Dispatch) != 0 {
		t.Fatal("unknown local result automatically redispatched", e)
	}
	seriesControlTest(t, f, v.InvocationID, "recover-local", dispatch.RunID)
	recovered, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(recovered.Dispatch) != 1 || !reflect.DeepEqual(recovered.Dispatch[0], dispatch) {
		t.Fatal("explicit local recovery changed original task", e)
	}
	if _, e = f.a.ProductionExecuteLocal(ctx, dispatch); e != nil {
		t.Fatal("original local activity retry", e)
	}
	if _, e = f.a.ProductionExecuteLocal(ctx, dispatch); e != nil {
		t.Fatal("terminal activity retry", e)
	}
	if e = f.a.ProductionChildFailed(ctx, dispatch); e != nil {
		t.Fatal("late failure downgraded actual delivered", e)
	}
	var candidateRaw []byte
	var generationState string
	if e = f.s.Pool.QueryRow(ctx, `SELECT state,result FROM series_adaptation_generations WHERE operation_id=$1`, renderRequest.OperationID).Scan(&generationState, &candidateRaw); e != nil {
		t.Fatal(e)
	}
	var candidate SeriesBoardCandidateV1
	if json.Unmarshal(candidateRaw, &candidate) != nil || generationState != "delivered" || candidate.TakeID == "" || candidate.AssetID == "" || candidate.PreviewDigest != checked.Digest {
		t.Fatal("actual candidate missing", generationState, string(candidateRaw))
	}
	var selected, takes, attempts int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE selected) FROM takes WHERE entity_id=$1`, v.Plan.Variants[0].OutputEntityID).Scan(&takes, &selected); e != nil || takes != 1 || selected != 0 {
		t.Fatal("duplicate or implicitly adopted candidate", takes, selected, e)
	}
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, admission.RunID).Scan(&attempts); e != nil || attempts != 0 || f.calls.Load() != 0 || counting.calls != 1 {
		t.Fatal("local recovery re-rendered or called provider", attempts, counting.calls, e)
	}
	// A delivered candidate is neither a human approval nor an adoption. Both
	// subsequent actions re-read the actual PNG, not only its database metadata.
	sourceVerifier := f.a.Repo.SeriesAssetVerifier
	f.a.Repo.SeriesAssetVerifier = func(c context.Context, p data.Principal, pin domain.SeriesAssetPinV1) (domain.SeriesAssetProofV1, error) {
		if pin.SHA256 == hash {
			return sourceVerifier(c, p, pin)
		}
		path, e := files.Resolve(c, p, pin.AssetID)
		if e != nil {
			return domain.SeriesAssetProofV1{}, e
		}
		b, e := os.ReadFile(path)
		if e != nil || domain.ScriptHash(string(b)) != pin.SHA256 || int64(len(b)) != pin.Size {
			return domain.SeriesAssetProofV1{}, errors.New("actual candidate bytes changed")
		}
		d, format, e := image.DecodeConfig(bytes.NewReader(b))
		if e != nil || format != "png" {
			return domain.SeriesAssetProofV1{}, errors.New("not an actual PNG")
		}
		return domain.SeriesAssetProofV1{AssetSHA256: pin.SHA256, Size: pin.Size, Streams: []domain.RenderStream{}, Image: &domain.RenderImage{Format: "png", Static: true, Width: d.Width, Height: d.Height, Orientation: 1}}, nil
	}
	v, e = f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || v.Variants[0].Candidate == nil || v.Variants[0].Review != nil {
		t.Fatal("delivered projection did not preserve unreviewed candidate", e)
	}
	adopt := domain.SeriesStepRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, OperationID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: v.Revision, VariantKey: v.Variants[0].Key, ExpectedVariantRevision: v.Variants[0].Revision, ExpectedPlanDigest: v.Variants[0].AcceptedPlanDigest, Kind: "candidate-adopt", Candidate: &candidate}
	if _, e = f.s.PreviewSeriesAdaptationStep(f.a.Repo.seriesSourceContext(ctx), f.p, f.project.ID, adopt); e == nil {
		t.Fatal("unreviewed actual candidate became adoptable")
	}
	digest, _ := domain.SeriesBoardCandidateDigestV1(candidate)
	a = seriesTestAction(v, "candidate-review")
	a.VariantKey, a.ExpectedVariantRevision = v.Variants[0].Key, v.Variants[0].Revision
	a.CandidateReview = &domain.SeriesCandidateDecisionV1{CandidateDigest: digest, Decision: "pass", ContentConfirmed: true, LayoutConfirmed: true, SafeAreaConfirmed: false, Notes: "实际查看内容、画面和安全区"}
	if _, e = f.a.Repo.ApplySeriesAdaptationAction(ctx, f.scope, a); e == nil {
		t.Fatal("missing explicit safe-area confirmation passed human review")
	}
	a.CandidateReview.SafeAreaConfirmed = true
	v = seriesApplyTest(t, f, a)
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE entity_id=$1 AND selected`, v.Plan.Variants[0].OutputEntityID).Scan(&selected); e != nil || selected != 0 {
		t.Fatal("human review silently adopted candidate", e)
	}
	adopt.ExpectedRevision = v.Revision
	adoptPlan, e := f.s.PreviewSeriesAdaptationStep(f.a.Repo.seriesSourceContext(ctx), f.p, f.project.ID, adopt)
	if e != nil {
		t.Fatal("reviewed candidate adoption preview", e)
	}
	adopted, e := f.s.ExecuteSeriesAdaptationStep(f.a.Repo.seriesSourceContext(ctx), f.p, f.project.ID, domain.SeriesExecuteStepV1{Plan: adoptPlan, EditLeases: storyEditLeaseProofs(t, f, v.InvocationID, adoptPlan.RequiredEditLeases)})
	if e != nil || adopted.State != "applied" {
		t.Fatal("original take selection", adopted, e)
	}
	adoptedGET, e := f.s.SeriesAdaptationStepReceipt(ctx, f.p, f.project.ID, f.scope.BranchID, v.InvocationID, adopt.OperationID)
	if e != nil || !reflect.DeepEqual(adopted, adoptedGET) {
		t.Fatal("adoption original GET changed", e)
	}
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE entity_id=$1 AND selected`, v.Plan.Variants[0].OutputEntityID).Scan(&selected); e != nil || selected != 1 || f.calls.Load() != 0 || counting.calls != 1 {
		t.Fatal("explicit adoption did not preserve one original candidate", e)
	}
	if root := os.Getenv("ORAFO_SERIES_TEST_EVIDENCE_DIR"); root != "" {
		out := filepath.Join(root, "archive-roundtrip")
		if e = os.MkdirAll(out, 0700); e != nil {
			t.Fatal(e)
		}
		for name, b := range map[string][]byte{"source-project.json": sourceRaw, "source-audit.json": marshal(audit), "imported-project.json": marshal(snap), "original.png": beforePNG, "imported.png": restoredPNG, "edited.png": editedPNG, "render-admission.json": marshal(admission), "render-candidate.json": candidateRaw, "output-command-receipt.json": marshal(stepReceipt), "candidate-review-projection.json": marshal(v), "adoption-plan.json": marshal(adoptPlan), "adoption-receipt.json": marshal(adopted)} {
			if e = os.WriteFile(filepath.Join(out, name), b, 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
}
