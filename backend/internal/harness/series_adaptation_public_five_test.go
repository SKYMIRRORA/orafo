package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"

	"orafo/internal/artboard"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/media"
)

// This executes five public-method variants with real local media and Canvas.
// Provider responses and human declarations remain explicitly synthetic.
func SeriesPublicFiveFixtureForTest(t *testing.T) *SeriesDubbingPackageFixtureForTestV1 {
	t.Helper()
	ctx := context.Background()
	dir := os.Getenv("ORAFO_ARTBOARD_RENDERER_DIR")
	if dir == "" {
		t.Skip("fixed Canvas runtime required")
	}
	renderer := artboard.Renderer{NodePath: "/usr/local/bin/node", Directory: dir}
	profile, e := renderer.Profile(ctx)
	if e != nil || len(profile.Fonts) == 0 {
		t.Fatal(e)
	}
	state := &seriesTranslationTestState{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		state.calls.Add(1)
		var request struct {
			Messages []gateway.Message `json:"messages"`
		}
		if e := json.NewDecoder(r.Body).Decode(&request); e != nil {
			t.Error(e)
		}
		state.mu.Lock()
		state.messages = request.Messages
		body := state.body
		state.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(domain.Row{"choices": []any{domain.Row{"finish_reason": "stop", "message": domain.Row{"role": "assistant", "content": body}}}, "usage": domain.Row{"prompt_tokens": 18, "completion_tokens": 35}})
	}))
	t.Cleanup(server.Close)
	var originalInstall MethodInstallReceipt
	var admittedRequest SeriesAdaptationRequestV1
	f, v := seriesSpeechConfiguredFixture(t, func(f *promptFixture, in *SeriesAdaptationRequestV1) {
		f.a.Gateway.Text = gateway.Channel{Endpoint: server.URL, Model: "local-series-public-translation", APIKey: "synthetic-only", AllowHTTP: true}
		f.a.Gateway.Client = server.Client()
		skill, e := ResolveSkill("orafo.series-adaptation@1.0.0")
		if e != nil {
			t.Fatal(e)
		}
		source, e := f.a.Repo.MethodSourcePage(ctx, f.scope, skill.ID, "")
		if e != nil || len(source.Versions) != 1 || methodRef(source.Versions[0]) != methodRef(skill) || !reflect.DeepEqual(source.Versions[0].DomainExecution, skill.DomainExecution) {
			t.Fatal("public fixed package unavailable", e)
		}
		originalInstall = methodEnabled(t, f, skill)
		in.SkillRef = methodRef(skill)
		in.MethodSelection = MethodSelection{InstallID: originalInstall.InstallID, ExpectedRevision: originalInstall.Revision, DependencyLockID: originalInstall.DependencyLockID}
		f.a.Repo.SeriesFontVerifier = func(_ context.Context, id string) (domain.SeriesFontProofV1, error) {
			for _, font := range profile.Fonts {
				if font.ID == id {
					return domain.SeriesFontProofV1{FontID: id, SHA256: font.SHA256}, nil
				}
			}
			return domain.SeriesFontProofV1{}, domain.E("font_missing", "actual fixed profile")
		}
		font := profile.Fonts[0]
		in.Input.OutputFonts = []domain.SeriesFontProofV1{{FontID: font.ID, SHA256: font.SHA256}}
		in.Input.Goal = "固定一份原片，交付横屏、竖屏、英文配音、封面和图文五个真实可编辑版本"
		in.Input.Budget.MaxTextRequests = 1
		in.Input.Budget.MaxOutputTokens = 1024
		in.Input.Budget.MaxVideoMilliseconds = 12000
		in.Input.Budget.MaxCommands = 100
		in.Input.Variants[0].Title = "竖屏配音版"
		in.Input.Variants[1].Title = "英文配音版"
		in.Input.Variants[1].TextLanguage = "en"
		in.Input.Variants[1].CaptionLanguage = "en"
		third := in.Input.Variants[0]
		third.Key = domain.ID()
		third.Title = "横屏原声版"
		third.Width = 320
		third.Height = 180
		third.AudioPolicy = "preserve"
		third.CaptionLanguage = ""
		cover := third
		cover.Key = domain.ID()
		cover.Title = "封面"
		cover.Kind = "cover"
		cover.Width = 320
		cover.Height = 240
		cover.DurationMS = 0
		cover.Format = "png"
		cover.AudioPolicy = "none"
		graphic := cover
		graphic.Key = domain.ID()
		graphic.Title = "图文"
		graphic.Kind = "graphic"
		graphic.Width = 320
		graphic.Height = 320
		in.Input.Variants = append(in.Input.Variants, third, cover, graphic)
		admittedRequest = *in
	})
	f, v, files := seriesSoundPreparedFixture(t, f, v)
	x := seriesDubbingFirstPreparedForTest(t, f, v, files)
	v = x.Invocation
	t.Log("public five: first original video adopted; beginning original translation")
	// The second version consumes an actual original creative Run and asset.
	translations := []domain.SeriesTranslationSegmentV1{}
	for _, u := range v.Plan.TextUnits {
		var text string
		switch u.Unit.Text {
		case "作者原话一":
			text = "Original line one"
		case "作者原话二":
			text = "Original line two"
		default:
			t.Fatal("unexpected original source text", u.Unit.Text)
		}
		translations = append(translations, domain.SeriesTranslationSegmentV1{SourceIDs: []string{u.Unit.ID}, Texts: []string{text}})
	}
	state.mu.Lock()
	state.body = string(marshal(domain.SeriesTranslationOutputV1{SchemaVersion: 1, Segments: translations}))
	state.mu.Unlock()
	key := v.Variants[1].Key
	focus := func(value SeriesAdaptationInvocationV1) SeriesAdaptationInvocationV1 {
		value.Variants = append([]SeriesAdaptationVariantV1{}, value.Variants...)
		value.Variants[0], value.Variants[1] = value.Variants[1], value.Variants[0]
		return value
	}
	req := seriesTranslationRequest(focus(v), 1)
	preview, e := f.svc.PreviewSeriesTranslation(ctx, f.scope, req)
	if e != nil {
		t.Fatal("public translation preview", e)
	}
	receipt, e := f.svc.CreateSeriesTranslation(ctx, f.scope, CreateSeriesTranslationV1{Preview: preview})
	if e != nil || receipt.State != "applied" {
		t.Fatal("public translation admission", receipt, e)
	}
	oldSink := f.a.Sink
	f.a.Sink = func(c context.Context, r Run, op string, file gateway.Artifact) (string, error) {
		if len(r.Scope.ObjectIDs) != 0 {
			t.Fatal("translation targeted an output")
		}
		provenance := domain.Row{"runId": r.ID, "branchId": r.Scope.BranchID}
		for name, value := range file.Provenance {
			provenance[name] = value
		}
		_, take, e := files.RegisterOperationInBranchWithProvenance(c, f.p, r.Scope.ProjectID, r.Scope.BranchID, "", op, file.Name, file.MIME, bytes.NewReader(file.Data), provenance)
		return "take:" + take.ID, e
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal("public translation dispatch", tick, e)
	}
	done, e := f.a.ExecuteStep(ctx, StepInput{RunID: receipt.RunID, Step: 1})
	if e != nil || done.Outcome != "completed" {
		t.Fatal("public translation actual Run", done, e)
	}
	if _, e = f.a.SetState(ctx, StateChange{RunID: receipt.RunID, State: Succeeded}); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal("public translation finish", e)
	}
	f.a.Sink = oldSink
	v, e = f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || len(v.TranslationGenerations) != 1 || v.TranslationGenerations[0].Result == nil || v.TranslationGenerations[0].Result.Proposal == nil {
		t.Fatal("original translation proposal missing", e)
	}
	proposal := v.TranslationGenerations[0].Result.Proposal
	d := *v.Variants[1].Draft
	d.TargetText = proposal.TargetText
	d.Alignment = proposal.Alignment
	for i := range d.Alignment {
		if d.Alignment[i].MeaningConfirmed {
			t.Fatal("translation self approved meaning")
		}
		d.Alignment[i].MeaningConfirmed = true
	}
	a := seriesTestAction(v, "variant-save")
	a.VariantKey = key
	a.ExpectedVariantRevision = v.Variants[1].Revision
	a.Draft = &d
	v = seriesApplyTest(t, f, a)
	x.Invocation = v
	t.Log("public five: original translation accepted by explicit synthetic author; preparing English audio")
	seriesPublicFiveSecondSpeechForTest(t, x)
	v = x.Invocation
	plans := media.NewPlanService(f.s, files)
	t.Cleanup(plans.Close)
	f.a.ProductVisualLocal = &ProductVisualLocal{Repo: f.a.Repo, Store: f.s, Assets: files, Renderer: renderer}
	if e = f.a.ConfigureSeriesAdaptationRuntime(f.s, files, plans); e != nil {
		t.Fatal("public original worker configuration", e)
	}
	local := f.a.SeriesLocal
	for index := 2; index < 5; index++ {
		z := v.Variants[index]
		var draft domain.SeriesVariantDraftV1
		if z.Spec.Kind == "video" {
			draft = *z.Draft
		} else {
			tick := int64(1500)
			visual := domain.DefaultClipVisual()
			draft = domain.SeriesVariantDraftV1{SchemaVersion: 1, VariantKey: z.Key, MasterDigest: v.Plan.MasterDigest, TargetText: []domain.SeriesTextUnitV1{}, Alignment: []domain.SeriesAlignmentLinkV1{}, Omitted: []domain.SeriesOmittedUnitV1{}, Pieces: []domain.SeriesTimePieceV1{}, Visuals: []domain.SeriesPieceVisualV1{}, Captions: []domain.SeriesCaptionPlacementV1{}, FrameTick: &tick, FrameVisual: &visual, EmbeddedText: "none-observed", EmbeddedTextConfirmed: true}
			frame, e := domain.SeriesFrameAssetIdentityV1(v.Plan, draft, z.Spec)
			if e != nil {
				t.Fatal(e)
			}
			board := domain.SeriesDesignDocumentV1{Width: z.Spec.Width, Height: z.Spec.Height, Background: "#000000", Elements: []domain.SeriesDesignLayerV1{{ID: domain.SeriesAdaptationDerivedIDV1(v.InvocationID, "frame-layer", z.Key), Type: "image", Width: float64(z.Spec.Width), Height: float64(z.Spec.Height), Opacity: 1, AssetID: frame}}}
			for n, source := range v.Plan.TextUnits {
				u := source.Unit
				draft.TargetText = append(draft.TargetText, u)
				ref := domain.SeriesUnitRefV1{ID: u.ID, Revision: u.Revision, TextSHA256: u.TextSHA256}
				draft.Alignment = append(draft.Alignment, domain.SeriesAlignmentLinkV1{ID: domain.ID(), Source: []domain.SeriesUnitRefV1{ref}, Target: []domain.SeriesUnitRefV1{ref}, MeaningConfirmed: true})
				board.Elements = append(board.Elements, domain.SeriesDesignLayerV1{ID: u.ID, Type: "text", X: 20, Y: float64(20 + n*60), Width: 280, Height: 50, Opacity: 1, Text: u.Text, FontFamily: profile.Fonts[0].ID, FontSize: 20, FontWeight: 400, LineHeight: 1.2, Color: "#ffffff"})
			}
			draft.Board = &board
		}
		a = seriesTestAction(v, "variant-save")
		a.VariantKey = z.Key
		a.ExpectedVariantRevision = v.Variants[index].Revision
		a.Draft = &draft
		v = seriesApplyTest(t, f, a)
		a = seriesTestAction(v, "variant-confirm")
		a.VariantKey = z.Key
		a.ExpectedVariantRevision = v.Variants[index].Revision
		a.ExpectedDraftDigest = v.Variants[index].Check.PlanDigest
		v = seriesApplyTest(t, f, a)
		step := domain.SeriesStepRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, OperationID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: v.Revision, VariantKey: z.Key, ExpectedVariantRevision: v.Variants[index].Revision, ExpectedPlanDigest: v.Variants[index].AcceptedPlanDigest, Kind: "output-create"}
		p, e := f.s.PreviewSeriesAdaptationStep(f.a.Repo.seriesSourceContext(ctx), f.p, f.project.ID, step)
		if e != nil {
			t.Fatal(e)
		}
		if r, e := f.s.ExecuteSeriesAdaptationStep(f.a.Repo.seriesSourceContext(ctx), f.p, f.project.ID, domain.SeriesExecuteStepV1{Plan: p}); e != nil || r.State != "applied" {
			t.Fatal(r, e)
		}
		v, e = f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
		if e != nil {
			t.Fatal(e)
		}
		if z.Spec.Kind == "video" {
			r := SeriesVideoRenderRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, OperationID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: v.Revision, VariantKey: z.Key, ExpectedVariantRevision: v.Variants[index].Revision, ExpectedPlanDigest: v.Variants[index].AcceptedPlanDigest, Generation: 1}
			p, e := local.PreviewSeriesVideoRender(ctx, f.scope, r)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = local.CreateSeriesVideoRender(ctx, f.scope, CreateSeriesVideoRenderV1{Preview: p}); e != nil {
				t.Fatal(e)
			}
		} else {
			r := SeriesBoardRenderRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, OperationID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: v.Revision, VariantKey: z.Key, ExpectedVariantRevision: v.Variants[index].Revision, ExpectedPlanDigest: v.Variants[index].AcceptedPlanDigest, Generation: 1}
			p, e := local.PreviewSeriesBoardRender(ctx, f.scope, r)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = local.CreateSeriesBoardRender(ctx, f.scope, CreateSeriesBoardRenderV1{Preview: p}); e != nil {
				t.Fatal(e)
			}
		}
		tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
		if e != nil || len(tick.Dispatch) != 1 {
			t.Fatal(tick, e)
		}
		if _, e = f.a.ProductionExecuteLocal(ctx, tick.Dispatch[0]); e != nil {
			t.Fatal(e)
		}
		v, e = f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
		if e != nil || v.Variants[index].Candidate == nil {
			t.Fatal("actual fifth output absent", e)
		}
		candidate := v.Variants[index].Candidate
		digest, e := domain.SeriesBoardCandidateDigestV1(*candidate)
		if e != nil {
			t.Fatal(e)
		}
		a = seriesTestAction(v, "candidate-review")
		a.VariantKey = z.Key
		a.ExpectedVariantRevision = v.Variants[index].Revision
		a.CandidateReview = &domain.SeriesCandidateDecisionV1{CandidateDigest: digest, ContentConfirmed: true, LayoutConfirmed: true, SafeAreaConfirmed: true, TimingConfirmed: z.Spec.Kind == "video", AudioConfirmed: z.Spec.Kind == "video", Decision: "pass", Notes: "Synthetic declaration verifies the original human gate; no actual human quality claim"}
		v = seriesApplyTest(t, f, a)
		step.Kind = "candidate-adopt"
		step.OperationID = domain.ID()
		step.ExpectedRevision = v.Revision
		step.ExpectedVariantRevision = v.Variants[index].Revision
		step.Candidate = candidate
		p, e = f.s.PreviewSeriesAdaptationStep(f.a.Repo.seriesSourceContext(ctx), f.p, f.project.ID, step)
		if e != nil {
			t.Fatal(e)
		}
		if r, e := f.s.ExecuteSeriesAdaptationStep(f.a.Repo.seriesSourceContext(ctx), f.p, f.project.ID, domain.SeriesExecuteStepV1{Plan: p, EditLeases: storyEditLeaseProofs(t, f, v.InvocationID, p.RequiredEditLeases)}); e != nil || r.State != "applied" {
			t.Fatal(r, e)
		}
		v, e = f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
		if e != nil {
			t.Fatal(e)
		}
	}
	if state.calls.Load() != 1 || !reflect.DeepEqual(state.messages, preview.Render.Messages) {
		t.Fatal("translation not exact original single Run")
	}
	for _, z := range v.Variants {
		if z.Adopted == nil {
			t.Fatal("five actual adoptions required")
		}
	}
	seriesSpeechWire(t, "public-translation-original", receipt)
	x.Invocation = v
	x.publicInstall = &originalInstall
	x.publicRequest = &admittedRequest
	return x
}

// Disable only after the original package has completed, then use original
// receipts and read-only production history without admitting fresh work.
func SeriesPublicFiveHistoryForTest(t *testing.T, x *SeriesDubbingPackageFixtureForTestV1) {
	t.Helper()
	ctx := context.Background()
	f, v := x.fixture, x.Invocation
	if x.publicInstall == nil || x.publicRequest == nil || v.Stage != "complete" {
		t.Fatal("original public package must complete before disable")
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || !tick.Done || len(tick.Dispatch) != 0 {
		t.Fatal("original public parent completion", tick, e)
	}
	v, e = f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || v.RunState != Succeeded {
		t.Fatal("original public parent not succeeded", v.RunState, e)
	}
	x.Invocation = v
	originalInstall, admittedRequest := *x.publicInstall, *x.publicRequest
	// Disable the public installation and recover the accepted original receipt.
	disabled := methodApply(t, f, methodPreviewCommand(t, f, "install.disable", originalInstall.InstallID, ""))
	if disabled.Status != "disabled" {
		t.Fatal(disabled)
	}
	old, e := f.a.Repo.MethodInstallReceipt(ctx, f.scope, originalInstall.ID)
	if e != nil || !reflect.DeepEqual(old, originalInstall) {
		t.Fatal("original installation history changed", e)
	}
	admission, e := f.a.Repo.SeriesAdaptationAdmission(ctx, f.scope, v.InvocationID)
	if e != nil || admission.State != "accepted" {
		t.Fatal("disabled method lost original history", e)
	}
	requestReplay := CreateSeriesAdaptationV1{Request: admittedRequest, ExpectedPlanDigest: admission.Request.ExpectedPlanDigest}
	if again, e := f.a.Repo.CreateSeriesAdaptationInvocation(ctx, f.scope, requestReplay, f.a.Gateway); e != nil || !reflect.DeepEqual(again, admission) {
		t.Fatal("original disabled replay changed", e)
	}
	history, e := f.a.Repo.SeriesAdaptationHistory(ctx, f.scope, "", 50)
	if e != nil || len(history.Items) != 1 || history.Items[0].AdoptedVariants != 5 {
		t.Fatal("public five original history missing", e)
	}
	seriesSpeechWire(t, "public-five-history", history)
	seriesSpeechWire(t, "public-install-original", old)
	seriesSpeechWire(t, "public-install-disabled", disabled)
}

func seriesPublicFiveSecondSpeechForTest(t *testing.T, x *SeriesDubbingPackageFixtureForTestV1) {
	seriesDubbingSecondPublicFiveForTest(t, x)
}
