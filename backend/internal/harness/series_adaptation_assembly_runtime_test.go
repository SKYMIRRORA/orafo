package harness

import (
	"bytes"
	"context"
	"errors"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/transcription"
	"reflect"
	"sync"
	"testing"
)

func TestSeriesAssemblyPGOriginalRunLostReplyRecoveryAndImmutablePCM(t *testing.T) {
	f, v, files := seriesSoundFilesFixture(t)
	ctx := context.Background()
	tts := narrationSyntheticSpeech(t, f, false)
	asr := &seriesSentenceASR{t: t}
	worker := &transcription.Activities{Store: f.s, Assets: files, Gateway: asr, SpoolRoot: t.TempDir()}
	master, other := marshal(v.Plan.Master), marshal(v.Variants[1])
	alignments := []domain.SeriesAssemblyAlignmentV1{}
	for index := 0; index < 2; index++ {
		r := seriesSoundRequest(t, f, v, index)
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
		var candidate *domain.SeriesAudioCandidateV1
		for _, g := range v.SoundGenerations {
			if g.OperationID == r.OperationID {
				candidate = g.Result.Candidate
			}
		}
		if candidate == nil {
			t.Fatal("actual sentence candidate missing")
		}
		digest, e := candidate.Digest()
		if e != nil {
			t.Fatal(e)
		}
		v, _ = seriesSpeechApplyTest(t, f, v, domain.SeriesSpeechOperationV1{Kind: "adopt", Accept: &domain.SeriesAudioAcceptanceV1{OperationID: r.OperationID, SegmentID: r.Segment.SegmentID, TakeID: candidate.TakeID, CandidateDigest: digest, Listened: true}})
		var started domain.SeriesStepReceiptV1
		v, started = seriesSpeechApplyTest(t, f, v, domain.SeriesSpeechOperationV1{Kind: "transcribe", Transcribe: &domain.SeriesTranscribeSentenceV1{OperationID: r.OperationID, SegmentID: r.Segment.SegmentID, TakeID: candidate.TakeID, CandidateDigest: digest, Language: "zh", Generation: 1}})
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
		alignments = append(alignments, domain.SeriesAssemblyAlignmentV1{SegmentID: r.Segment.SegmentID, JobID: started.Result.CommandID, TranscriptRevision: 1})
	}
	request := func() domain.SeriesAssemblyRequestV1 {
		var revision int64
		if e := f.s.Pool.QueryRow(ctx, `SELECT revision FROM speech_documents WHERE id=$1`, domain.SeriesSpeechDocumentIDV1(v.InvocationID, v.Variants[0].Key)).Scan(&revision); e != nil {
			t.Fatal(e)
		}
		return domain.SeriesAssemblyRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, OperationID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: v.Revision, VariantKey: v.Variants[0].Key, ExpectedVariantRevision: v.Variants[0].Revision, ExpectedPlanDigest: v.Variants[0].Check.PlanDigest, DocumentRevision: revision, Alignments: append([]domain.SeriesAssemblyAlignmentV1{}, alignments...), PadToVariant: true}
	}
	read := func(r domain.SeriesAssemblyRequestV1) (domain.SeriesAssemblySourceV1, error) {
		return f.s.PreviewSeriesAssemblySource(f.a.Repo.seriesSourceContext(ctx), f.p, f.project.ID, r)
	}
	if _, e := read(request()); e == nil {
		t.Fatal("provider timing falsely counted as human checked")
	}
	for i, a := range alignments {
		patches := []domain.TranscriptSegmentPatch{}
		for _, g := range v.Transcriptions {
			if g.JobID == a.JobID {
				if g.Transcript == nil {
					t.Fatal("ASR transcript missing")
				}
				for _, s := range g.Transcript.Document.Segments {
					patches = append(patches, domain.TranscriptSegmentPatch{ID: s.ID, ConfirmTiming: true})
				}
			}
		}
		if len(patches) != 2 {
			t.Fatal("expected actual two ASR parts")
		}
		v, _ = seriesSpeechApplyTest(t, f, v, domain.SeriesSpeechOperationV1{Kind: "alignment-correct", Alignment: &domain.SeriesAlignmentEditV1{JobID: a.JobID, TranscriptRevision: a.TranscriptRevision, Patches: patches, Reason: "作者逐段试听并确认实际时间"}})
		alignments[i].TranscriptRevision++
	}

	local := f.a.SeriesLocal
	local.Assets = files
	sourceRequest := request()
	r := SeriesAssemblyRenderRequestV1{SchemaVersion: 1, InvocationID: sourceRequest.InvocationID, OperationID: sourceRequest.OperationID, BranchID: sourceRequest.BranchID, ExpectedRevision: sourceRequest.ExpectedRevision, VariantKey: sourceRequest.VariantKey, ExpectedVariantRevision: sourceRequest.ExpectedVariantRevision, ExpectedPlanDigest: sourceRequest.ExpectedPlanDigest, DocumentRevision: sourceRequest.DocumentRevision, Alignments: sourceRequest.Alignments, PadToVariant: true, Generation: 1}
	checked, e := local.PreviewSeriesAssemblyRender(ctx, f.scope, r)
	if e != nil {
		t.Fatal(e)
	}
	if checked.AssemblyPlan.OutputSamples != 96000 || tts.Load() != 2 || asr.calls != 2 {
		t.Fatal("preview changed paid work", checked, tts.Load(), asr.calls)
	}
	in := CreateSeriesAssemblyRenderV1{Preview: checked}
	receipts := make([]SeriesAssemblyRenderReceiptV1, 3)
	errs := make([]error, 3)
	var wg sync.WaitGroup
	for i := range receipts {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			receipts[i], errs[i] = local.CreateSeriesAssemblyRender(ctx, f.scope, in)
		}(i)
	}
	wg.Wait()
	got, e := f.a.Repo.SeriesAssemblyRenderReceipt(ctx, f.scope, v.InvocationID, r.OperationID)
	if e != nil || got.State != "applied" {
		t.Fatal(got, e)
	}
	for i, x := range receipts {
		if errs[i] != nil || !reflect.DeepEqual(x, got) {
			t.Fatal("duplicate POST did not recover same receipt", i, x, errs[i])
		}
	}
	bad := in
	bad.Preview.Request.PadToVariant = false
	bad.Preview.Digest = seriesAssemblyRenderDigest(bad.Preview)
	if _, e = local.CreateSeriesAssemblyRender(ctx, f.scope, bad); e == nil {
		t.Fatal("same ID accepted changed source")
	}
	originalSink := f.a.Sink
	lost := true
	f.a.Sink = func(c context.Context, run Run, op string, a gateway.Artifact) (string, error) {
		ref, e := originalSink(c, run, op, a)
		if e == nil && lost {
			lost = false
			return "", errors.New("synthetic lost local registration reply")
		}
		return ref, e
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	dispatch := tick.Dispatch[0]
	if dispatch.Provider || dispatch.ExecutionKind != "local-recipe" {
		t.Fatal("local assembly dispatched provider", dispatch)
	}
	if _, e = f.a.ProductionExecuteLocal(ctx, dispatch); e == nil {
		t.Fatal("expected lost reply")
	}
	if e = f.a.ProductionChildFailed(ctx, dispatch); e != nil {
		t.Fatal(e)
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(tick.Dispatch) != 0 {
		t.Fatal("unknown retried automatically", tick, e)
	}
	seriesControlTest(t, f, v.InvocationID, "recover-local", dispatch.RunID)
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 || !reflect.DeepEqual(dispatch, tick.Dispatch[0]) {
		t.Fatal("recovery replaced original Run", tick, e)
	}
	if _, e = f.a.ProductionExecuteLocal(ctx, dispatch); e != nil {
		t.Fatal(e)
	}
	if e = f.a.ProductionChildFailed(ctx, dispatch); e != nil {
		t.Fatal(e)
	}
	fresh, e := f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || len(fresh.AssemblyGenerations) != 1 || fresh.AssemblyGenerations[0].Candidate == nil {
		t.Fatal("actual assembly projection missing", fresh, e)
	}
	candidate := *fresh.AssemblyGenerations[0].Candidate
	wav, e := f.a.LoadAsset(ctx, f.scope, candidate.Candidate.AssetID)
	if e != nil || imageHash(wav) != checked.AssemblyPlan.SHA256 || imageHash(wav[44:]) != checked.AssemblyPlan.PCMSHA256 {
		t.Fatal("saved full PCM changed", e)
	}
	var n, selected, attempts int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE selected),(SELECT count(*) FROM runtime_attempts WHERE run_id=$2) FROM takes WHERE entity_id=$1 AND provenance->>'kind'='series_local_assembly'`, domain.SeriesSpeechEntityIDV1(v.InvocationID, r.VariantKey), dispatch.RunID).Scan(&n, &selected, &attempts); e != nil || n != 1 || selected != 0 || attempts != 0 || tts.Load() != 2 || asr.calls != 2 || !bytes.Equal(master, marshal(fresh.Plan.Master)) || !bytes.Equal(other, marshal(fresh.Variants[1])) {
		t.Fatal("recovery changed source, approvals or paid work", n, selected, attempts, tts.Load(), asr.calls, e)
	}
	again, e := f.a.Repo.SeriesAssemblyRenderReceipt(ctx, f.scope, v.InvocationID, r.OperationID)
	if e != nil || !reflect.DeepEqual(got, again) {
		t.Fatal("original GET mutated", e)
	}
	seriesSpeechWire(t, "assembly-create-preview", checked)
	seriesSpeechWire(t, "assembly-create-applied", got)
	seriesSpeechWire(t, "assembly-delivered", fresh)
	seriesSpeechWire(t, "assembly-candidate", candidate)
}
