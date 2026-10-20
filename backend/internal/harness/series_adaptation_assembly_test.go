package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"orafo/internal/media"
	"orafo/internal/transcription"
	"testing"
)

func TestSeriesAssemblyPGAdoptedTwoSentencesActualTimingAndImmutablePCM(t *testing.T) {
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
	before := marshal(v)
	r := request()
	source, e := read(r)
	if e != nil {
		t.Fatal(e)
	}
	wav, plan, e := media.CompileSeriesAssemblyV1(ctx, source, func(c context.Context, id string) ([]byte, error) { return f.a.LoadAsset(c, f.scope, id) })
	if e != nil {
		t.Fatal(e)
	}
	if len(plan.Captions) != 4 || plan.Captions[2].StartMS != 243 || plan.OriginalSamples != 2000 || plan.PaddingSamples != 16 || plan.PauseSamples != 9600 || plan.OutputSamples != 96000 || plan.DurationMS != 4000 {
		t.Fatal("actual source offsets or PCM length lost", plan)
	}
	for i, p := range source.Parts {
		raw, e := f.a.LoadAsset(ctx, f.scope, p.Candidate.AssetID)
		if e != nil {
			t.Fatal(e)
		}
		aligned, proof, e := media.PrepareNarrationMillisecondWAV(raw, domain.NarrationAudioCandidateV1{TakeID: p.Candidate.TakeID, AssetID: p.Candidate.AssetID, SHA256: p.Candidate.SHA256, Bytes: p.Candidate.Bytes, SampleRate: 24000, Samples: p.Candidate.Samples, PCMSHA256: p.Candidate.PCMSHA256})
		if e != nil {
			t.Fatal(e)
		}
		start := 44 + int(plan.Placements[i].StartSample)*2
		if !bytes.Equal(wav[start:start+int(proof.OriginalSamples)*2], aligned[44:44+int(proof.OriginalSamples)*2]) {
			t.Fatal("paid PCM was changed")
		}
	}
	fresh, e := f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || !bytes.Equal(before, marshal(fresh)) || !bytes.Equal(master, marshal(fresh.Plan.Master)) || !bytes.Equal(other, marshal(fresh.Variants[1])) || tts.Load() != 2 || asr.calls != 2 {
		t.Fatal("read-only compilation changed parent/source or duplicated provider", e, tts.Load(), asr.calls)
	}
	seriesSpeechWire(t, "assembly-request", r)
	seriesSpeechWire(t, "assembly-source", source)
	seriesSpeechWire(t, "assembly-plan", plan)
	for _, kind := range []string{"stale-document", "foreign-job", "wrong-order", "missing-sentence", "implicit-tail"} {
		bad := r
		bad.Alignments = append([]domain.SeriesAssemblyAlignmentV1{}, r.Alignments...)
		switch kind {
		case "stale-document":
			bad.DocumentRevision--
		case "foreign-job":
			bad.Alignments[0].JobID = domain.ID()
		case "wrong-order":
			bad.Alignments[0], bad.Alignments[1] = bad.Alignments[1], bad.Alignments[0]
		case "missing-sentence":
			bad.Alignments = bad.Alignments[:1]
		case "implicit-tail":
			bad.PadToVariant = false
		}
		got, err := read(bad)
		if err == nil {
			_, _, err = media.CompileSeriesAssemblyV1(ctx, got, func(c context.Context, id string) ([]byte, error) { return f.a.LoadAsset(c, f.scope, id) })
		}
		if err == nil {
			t.Fatal("accepted invalid source", kind)
		}
	}
	// A later human text edit invalidates only the local assembly. Original TTS,
	// ASR and their immutable results remain, and no automatic request is sent.
	text := "校时之后改字，须重新确认"
	edit := domain.SeriesAlignmentEditV1{JobID: source.Parts[0].TranscriptID, TranscriptRevision: source.Parts[0].TranscriptRevision, Patches: []domain.TranscriptSegmentPatch{{ID: source.Parts[0].Transcript.Segments[0].ID, Text: &text}}, Reason: "作者明确改字幕原话"}
	v, _ = seriesSpeechApplyTest(t, f, v, domain.SeriesSpeechOperationV1{Kind: "alignment-correct", Alignment: &edit})
	alignments[0].TranscriptRevision++
	if _, e = read(request()); e == nil {
		t.Fatal("changed transcript inherited old human timing")
	}
	if tts.Load() != 2 || asr.calls != 2 {
		t.Fatal("local source checks repeated paid work")
	}
	var saved domain.SeriesAssemblyPlanV1
	if e = json.Unmarshal(marshal(plan), &saved); e != nil || saved.SourceDigest != plan.SourceDigest {
		t.Fatal("original plan was mutated", e)
	}
}
