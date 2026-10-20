package harness

import (
	"context"
	"orafo/internal/domain"
	"orafo/internal/media"
	"orafo/internal/transcription"
	"os"
	"strings"
	"testing"
)

// This is an isolated, synthetic second version. Human declarations are test
// inputs and are never presented as actual listening acceptance.
func seriesDubbingSecondPublicFiveForTest(t *testing.T, x *SeriesDubbingPackageFixtureForTestV1) {
	t.Helper()
	ctx := context.Background()
	f, files, v := x.fixture, x.Assets, x.Invocation
	key := v.Variants[1].Key
	focus := func(value SeriesAdaptationInvocationV1) SeriesAdaptationInvocationV1 {
		value.Variants = append([]SeriesAdaptationVariantV1{}, value.Variants...)
		for i, p := range value.Variants {
			if p.Key == key {
				value.Variants[0], value.Variants[i] = value.Variants[i], value.Variants[0]
				break
			}
		}
		return value
	}
	apply := func(op domain.SeriesSpeechOperationV1) { v, _ = seriesSpeechApplyTest(t, f, focus(v), op) }
	apply(domain.SeriesSpeechOperationV1{Kind: "output-create"})
	apply(domain.SeriesSpeechOperationV1{Kind: "initialize"})
	voice := domain.VoiceVersion{ID: domain.ID(), RoleID: domain.SeriesSpeechRoleIDV1(v.InvocationID, key), Name: "第二版固定测试声线", Provider: "dashscope", Model: "qwen3-tts-flash", Voice: "Cherry", Language: "English"}
	apply(domain.SeriesSpeechOperationV1{Kind: "voice-create", Voice: &voice})
	parts := []domain.FilmSpeechSegmentEditV1{}
	for _, u := range focus(v).Variants[0].Draft.TargetText {
		parts = append(parts, domain.FilmSpeechSegmentEditV1{ID: u.ID, Text: u.Text, VoiceVersionID: voice.ID, PauseAfterMS: 240})
	}
	apply(domain.SeriesSpeechOperationV1{Kind: "save", Segments: parts})
	paid := narrationSyntheticSpeech(t, f, false)
	asr := &seriesSentenceASR{t: t}
	worker := &transcription.Activities{Store: f.s, Assets: files, Gateway: asr, SpoolRoot: t.TempDir()}
	aligns := []domain.SeriesAssemblyAlignmentV1{}
	for index := range parts {
		r := seriesSoundRequest(t, f, focus(v), index)
		preview, e := f.svc.PreviewSeriesSound(ctx, f.scope, r)
		if e != nil {
			t.Fatal(e)
		}
		receipt, e := f.svc.CreateSeriesSound(ctx, f.scope, CreateSeriesSoundV1{Preview: preview})
		if e != nil {
			t.Fatal(e)
		}
		tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
		if e != nil || len(tick.Dispatch) != 1 {
			t.Fatal(tick, e)
		}
		result, e := f.a.ExecuteStep(ctx, StepInput{RunID: receipt.RunID, Step: 1})
		if e != nil || result.Outcome != "completed" {
			t.Fatal(result, e)
		}
		if _, e = f.a.SetState(ctx, StateChange{RunID: receipt.RunID, State: Succeeded}); e != nil {
			t.Fatal(e)
		}
		if _, e = f.a.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
			t.Fatal(e)
		}
		v, e = f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
		if e != nil {
			t.Fatal(e)
		}
		var c *domain.SeriesAudioCandidateV1
		for _, g := range v.SoundGenerations {
			if g.OperationID == r.OperationID {
				c = g.Result.Candidate
			}
		}
		if c == nil {
			t.Fatal("actual second sentence candidate missing")
		}
		digest, e := c.Digest()
		if e != nil {
			t.Fatal(e)
		}
		apply(domain.SeriesSpeechOperationV1{Kind: "adopt", Accept: &domain.SeriesAudioAcceptanceV1{OperationID: r.OperationID, SegmentID: r.Segment.SegmentID, TakeID: c.TakeID, CandidateDigest: digest, Listened: true}})
		var started domain.SeriesStepReceiptV1
		v, started = seriesSpeechApplyTest(t, f, focus(v), domain.SeriesSpeechOperationV1{Kind: "transcribe", Transcribe: &domain.SeriesTranscribeSentenceV1{OperationID: r.OperationID, SegmentID: r.Segment.SegmentID, TakeID: c.TakeID, CandidateDigest: digest, Language: "en", Generation: 1}})
		if e = worker.Execute(ctx, started.Result.CommandID); e != nil {
			t.Fatal(e)
		}
		if _, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID}); e != nil {
			t.Fatal(e)
		}
		v, e = f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
		if e != nil {
			t.Fatal(e)
		}
		var tr SeriesTranscriptionV1
		for _, g := range v.Transcriptions {
			if g.JobID == started.Result.CommandID {
				tr = g
			}
		}
		if tr.Transcript == nil {
			t.Fatal("actual second ASR missing")
		}
		patches := []domain.TranscriptSegmentPatch{}
		words := strings.SplitN(parts[index].Text, " ", 2)
		if len(words) != 2 || len(tr.Transcript.Document.Segments) != 2 {
			t.Fatal("expected actual two word timings")
		}
		for j, s := range tr.Transcript.Document.Segments {
			text := words[j]
			patches = append(patches, domain.TranscriptSegmentPatch{ID: s.ID, Text: &text, ConfirmTiming: true})
		}
		apply(domain.SeriesSpeechOperationV1{Kind: "alignment-correct", Alignment: &domain.SeriesAlignmentEditV1{JobID: tr.JobID, TranscriptRevision: tr.Transcript.Revision, Patches: patches, Reason: "Synthetic explicit confirmation exercises the original command"}})
		aligns = append(aligns, domain.SeriesAssemblyAlignmentV1{SegmentID: r.Segment.SegmentID, JobID: tr.JobID, TranscriptRevision: tr.Transcript.Revision + 1})
	}
	request := func() domain.SeriesAssemblyRequestV1 {
		var revision int64
		if e := f.s.Pool.QueryRow(ctx, `SELECT revision FROM speech_documents WHERE id=$1`, domain.SeriesSpeechDocumentIDV1(v.InvocationID, key)).Scan(&revision); e != nil {
			t.Fatal(e)
		}
		z := focus(v).Variants[0]
		return domain.SeriesAssemblyRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, OperationID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: v.Revision, VariantKey: key, ExpectedVariantRevision: z.Revision, ExpectedPlanDigest: z.Check.PlanDigest, DocumentRevision: revision, Alignments: aligns, PadToVariant: true}
	}
	source, e := f.s.PreviewSeriesAssemblySource(f.a.Repo.seriesSourceContext(ctx), f.p, f.project.ID, request())
	if e != nil {
		t.Fatal(e)
	}
	_, timing, e := media.CompileSeriesAssemblyV1(ctx, source, func(c context.Context, id string) ([]byte, error) {
		p, e := files.Resolve(c, f.p, id)
		if e != nil {
			return nil, e
		}
		return os.ReadFile(p)
	})
	if e != nil {
		t.Fatal(e)
	}
	d := *focus(v).Variants[0].Draft
	ranges := map[string]domain.SeriesTimeRangeV1{}
	for _, c := range timing.Captions {
		r, ok := ranges[c.SegmentID]
		if !ok {
			r = domain.SeriesTimeRangeV1{StartTick: c.StartMS, EndTick: c.EndMS, Timebase: 1000}
		} else {
			r.StartTick = min(r.StartTick, c.StartMS)
			r.EndTick = max(r.EndTick, c.EndMS)
		}
		ranges[c.SegmentID] = r
	}
	for _, u := range d.TargetText {
		d.Captions = append(d.Captions, domain.SeriesCaptionPlacementV1{UnitID: u.ID, Range: ranges[u.ID]})
	}
	style := domain.DefaultCaptionStyle()
	style.FontSizeBP = 1000
	d.CaptionStyle = &style
	action := seriesTestAction(v, "variant-save")
	action.VariantKey = key
	action.ExpectedVariantRevision = focus(v).Variants[0].Revision
	action.Draft = &d
	v = seriesApplyTest(t, f, action)
	action = seriesTestAction(v, "variant-confirm")
	action.VariantKey = key
	action.ExpectedVariantRevision = focus(v).Variants[0].Revision
	action.ExpectedDraftDigest = focus(v).Variants[0].Check.PlanDigest
	v = seriesApplyTest(t, f, action)
	step := domain.SeriesStepRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, OperationID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: v.Revision, VariantKey: key, ExpectedVariantRevision: focus(v).Variants[0].Revision, ExpectedPlanDigest: focus(v).Variants[0].AcceptedPlanDigest, Kind: "output-create"}
	plan, e := f.s.PreviewSeriesAdaptationStep(f.a.Repo.seriesSourceContext(ctx), f.p, f.project.ID, step)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.ExecuteSeriesAdaptationStep(f.a.Repo.seriesSourceContext(ctx), f.p, f.project.ID, domain.SeriesExecuteStepV1{Plan: plan}); e != nil {
		t.Fatal(e)
	}
	v, e = f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	local := f.a.SeriesLocal
	src := request()
	r := SeriesAssemblyRenderRequestV1{SchemaVersion: 1, InvocationID: src.InvocationID, OperationID: src.OperationID, BranchID: src.BranchID, ExpectedRevision: src.ExpectedRevision, VariantKey: key, ExpectedVariantRevision: src.ExpectedVariantRevision, ExpectedPlanDigest: src.ExpectedPlanDigest, DocumentRevision: src.DocumentRevision, Alignments: aligns, PadToVariant: true, Generation: 1}
	preview, e := local.PreviewSeriesAssemblyRender(ctx, f.scope, r)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = local.CreateSeriesAssemblyRender(ctx, f.scope, CreateSeriesAssemblyRenderV1{Preview: preview}); e != nil {
		t.Fatal(e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	if _, e = f.a.ProductionExecuteLocal(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	v, e = f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	var mixed *SeriesAssemblyCandidateV1
	for _, g := range v.AssemblyGenerations {
		if g.VariantKey == key {
			mixed = g.Candidate
		}
	}
	if mixed == nil {
		t.Fatal("actual full second assembly missing")
	}
	vr := SeriesVideoRenderRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, OperationID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: v.Revision, VariantKey: key, ExpectedVariantRevision: focus(v).Variants[0].Revision, ExpectedPlanDigest: focus(v).Variants[0].AcceptedPlanDigest, Generation: 1, Dubbing: &domain.SeriesDubbingSelectionV1{OperationID: r.OperationID, CandidateDigest: domain.RenderDigest(*mixed), Listened: true}}
	checked, e := local.PreviewSeriesVideoRender(ctx, f.scope, vr)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = local.CreateSeriesVideoRender(ctx, f.scope, CreateSeriesVideoRenderV1{Preview: checked}); e != nil {
		t.Fatal(e)
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	if _, e = f.a.ProductionExecuteLocal(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	v, e = f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	candidate := focus(v).Variants[0].Candidate
	if candidate == nil {
		t.Fatal("actual second video missing")
	}
	digest, _ := domain.SeriesBoardCandidateDigestV1(*candidate)
	action = seriesTestAction(v, "candidate-review")
	action.VariantKey = key
	action.ExpectedVariantRevision = focus(v).Variants[0].Revision
	action.CandidateReview = &domain.SeriesCandidateDecisionV1{CandidateDigest: digest, Decision: "pass", ContentConfirmed: true, LayoutConfirmed: true, SafeAreaConfirmed: true, TimingConfirmed: true, AudioConfirmed: true, Notes: "Synthetic explicit two-version review"}
	v = seriesApplyTest(t, f, action)
	step.Kind = "candidate-adopt"
	step.OperationID = domain.ID()
	step.ExpectedRevision = v.Revision
	step.Candidate = candidate
	plan, e = f.s.PreviewSeriesAdaptationStep(f.a.Repo.seriesSourceContext(ctx), f.p, f.project.ID, step)
	if e != nil {
		t.Fatal(e)
	}
	if receipt, e := f.s.ExecuteSeriesAdaptationStep(f.a.Repo.seriesSourceContext(ctx), f.p, f.project.ID, domain.SeriesExecuteStepV1{Plan: plan, EditLeases: storyEditLeaseProofs(t, f, v.InvocationID, plan.RequiredEditLeases)}); e != nil || receipt.State != "applied" {
		t.Fatal(receipt, e)
	}
	v, e = f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	if paid.Load() != 2 || asr.calls != 2 || len(v.SoundGenerations) != 4 || len(v.Transcriptions) != 4 || len(v.AssemblyGenerations) != 2 || len(v.VideoGenerations) != 2 {
		t.Fatal("full two-version original work counts differ")
	}
	for _, z := range v.Variants[:2] {
		if z.Adopted == nil {
			t.Fatal("full variant adoption missing")
		}
	}
	x.Invocation = v
}
