package harness

import (
	"bytes"
	"context"
	"errors"
	"go.temporal.io/sdk/temporal"
	"orafo/internal/assets"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/transcription"
	"reflect"
	"testing"
)

type seriesSentenceASR struct {
	t       *testing.T
	calls   int
	unknown bool
}

func (p *seriesSentenceASR) ValidateTranscription(gateway.TranscriptionInput) error { return nil }
func (p *seriesSentenceASR) Transcribe(ctx context.Context, in gateway.TranscriptionInput) (gateway.Transcript, error) {
	p.calls++
	if in.DurationMillis != 41 || len(in.Data) < 1300 || string(in.Data[:4]) != "RIFF" {
		p.t.Fatal("not original fixed sentence audio", in.DurationMillis, len(in.Data))
	}
	if p.unknown {
		return gateway.Transcript{}, &gateway.Error{Code: "SYNTHETIC_REPLY_LOST", Message: "本地合成测试：未读到原ASR回应", Certainty: "unknown_outcome"}
	}
	return gateway.Transcript{ProviderRequestID: "synthetic-series-original-sentence", Duration: .041, Speakers: 1, Segments: []gateway.TranscriptSegment{{ID: 0, Start: .001, End: .020, Speaker: "narrator", Text: "作者"}, {ID: 1, Start: .022, End: .040, Speaker: "narrator", Text: "原话一"}}}, nil
}
func seriesAdoptedSoundFixture(t *testing.T) (*promptFixture, SeriesAdaptationInvocationV1, *assets.Service, domain.SeriesTranscribeSentenceV1) {
	t.Helper()
	ctx := context.Background()
	f, v, files := seriesSoundFilesFixture(t)
	calls := narrationSyntheticSpeech(t, f, false)
	request := seriesSoundRequest(t, f, v, 0)
	preview, e := f.svc.PreviewSeriesSound(ctx, f.scope, request)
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
	if e != nil || len(v.SoundGenerations) != 1 || v.SoundGenerations[0].Result.Candidate == nil {
		t.Fatal(v, e)
	}
	candidate := v.SoundGenerations[0].Result.Candidate
	digest, e := candidate.Digest()
	if e != nil {
		t.Fatal(e)
	}
	v, _ = seriesSpeechApplyTest(t, f, v, domain.SeriesSpeechOperationV1{Kind: "adopt", Accept: &domain.SeriesAudioAcceptanceV1{OperationID: request.OperationID, SegmentID: request.Segment.SegmentID, TakeID: candidate.TakeID, CandidateDigest: digest, Listened: true}})
	if calls.Load() != 1 {
		t.Fatal("fixture duplicated speech")
	}
	return f, v, files, domain.SeriesTranscribeSentenceV1{OperationID: request.OperationID, SegmentID: request.Segment.SegmentID, TakeID: candidate.TakeID, CandidateDigest: digest, Language: "zh", Generation: 1}
}
func seriesASRFixture(t *testing.T) (*promptFixture, SeriesAdaptationInvocationV1, *assets.Service, domain.SeriesStepReceiptV1) {
	t.Helper()
	f, v, files, selection := seriesAdoptedSoundFixture(t)
	v, receipt := seriesSpeechApplyTest(t, f, v, domain.SeriesSpeechOperationV1{Kind: "transcribe", Transcribe: &selection})
	if receipt.Result == nil || len(receipt.Result.Changes) != 1 || receipt.Result.Changes[0].ResourceType != "transcriptionJob" {
		t.Fatal("not exact original transcript.start", receipt)
	}
	seriesSpeechWire(t, "asr-applied", receipt)
	seriesSpeechWire(t, "asr-queued", v)
	return f, v, files, receipt
}
func TestSeriesASRPGAdoptedSentencePauseResumeHeadAdvanceAndOriginalGET(t *testing.T) {
	f, v, files, receipt := seriesASRFixture(t)
	ctx := context.Background()
	other := marshal(v.Variants[1])
	master := marshal(v.Plan.Master)
	provider := &seriesSentenceASR{t: t}
	worker := &transcription.Activities{Store: f.s, Assets: files, Gateway: provider, SpoolRoot: t.TempDir()}
	seriesControlTest(t, f, v.InvocationID, "pause", "")
	err := worker.Execute(ctx, receipt.Result.CommandID)
	var paused *temporal.ApplicationError
	if !errors.As(err, &paused) || paused.Type() != "SeriesMethodPaused" || provider.calls != 0 {
		t.Fatal("pause lost original job", err, provider.calls)
	}
	seriesControlTest(t, f, v.InvocationID, "resume", "")
	if _, e := f.s.Pool.Exec(ctx, `UPDATE creative_entities SET title='修改当前标题，固定音频不变',revision=revision+1 WHERE id=$1`, domain.SeriesSpeechEntityIDV1(v.InvocationID, v.Variants[0].Key)); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		if e := worker.Execute(ctx, receipt.Result.CommandID); e != nil {
			t.Fatal(e)
		}
	}
	var state, message string
	if e := f.s.Pool.QueryRow(ctx, `SELECT state,COALESCE(error_message,'') FROM transcription_jobs WHERE id=$1`, receipt.Result.CommandID).Scan(&state, &message); e != nil || state != "ready" {
		t.Fatal(state, message, e)
	}
	if _, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID}); e != nil {
		t.Fatal(e)
	}
	fresh, e := f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || len(fresh.Transcriptions) != 1 {
		t.Fatal(fresh, e)
	}
	tr := fresh.Transcriptions[0]
	if tr.JobID != receipt.Result.CommandID || tr.State != "delivered" || tr.Transcript == nil || len(tr.Transcript.Document.Segments) != 2 || tr.Transcript.Document.Segments[0].Alignment == "human_checked" || fresh.Usage.ASRRequests != 1 || fresh.Usage.ASRMilliseconds != 41 || provider.calls != 1 {
		t.Fatal("lost actual source/human boundary", tr, fresh.Usage, provider.calls)
	}
	if !bytes.Equal(other, marshal(fresh.Variants[1])) || !bytes.Equal(master, marshal(fresh.Plan.Master)) {
		t.Fatal("other variant or master changed")
	}
	got, e := f.s.SeriesAdaptationStepReceipt(ctx, f.p, f.project.ID, f.scope.BranchID, v.InvocationID, receipt.OperationID)
	if e != nil || !reflect.DeepEqual(got, receipt) {
		t.Fatal("GET changed original command", e)
	}
	seriesSpeechWire(t, "asr-ready", fresh)
}
func TestSeriesASRPGUnknownOriginalJobNoRepeatAndEndAfterRevocation(t *testing.T) {
	f, v, files, receipt := seriesASRFixture(t)
	ctx := context.Background()
	provider := &seriesSentenceASR{t: t, unknown: true}
	worker := &transcription.Activities{Store: f.s, Assets: files, Gateway: provider, SpoolRoot: t.TempDir()}
	if e := worker.Execute(ctx, receipt.Result.CommandID); e != nil {
		t.Fatal(e)
	}
	if _, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID}); e != nil {
		t.Fatal(e)
	}
	v, e := f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || v.Transcriptions[0].State != "unknown" || v.RunState != WaitingExternal {
		t.Fatal(v, e)
	}
	again := *receipt.Request.Request.Speech.Transcribe
	again.Generation = 2
	if _, e = f.s.PreviewSeriesAdaptationStep(f.a.Repo.seriesSourceContext(ctx), f.p, f.project.ID, seriesSpeechRequest(v, domain.SeriesSpeechOperationV1{Kind: "transcribe", Transcribe: &again})); e == nil {
		t.Fatal("unknown admitted another job")
	}
	seriesControlTest(t, f, v.InvocationID, "end", "")
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 3; i++ {
		if e = worker.Execute(ctx, receipt.Result.CommandID); e != nil {
			t.Fatal(e)
		}
		tick, err := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
		if err != nil || tick.Done || len(tick.Dispatch) != 0 {
			t.Fatal("unknown falsely ended", tick, err)
		}
		got, err := f.s.SeriesAdaptationStepReceipt(ctx, f.p, f.project.ID, f.scope.BranchID, v.InvocationID, receipt.OperationID)
		if err != nil || !reflect.DeepEqual(got, receipt) {
			t.Fatal(err)
		}
	}
	if provider.calls != 1 {
		t.Fatal("unknown repeated", provider.calls)
	}
	fresh, e := f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || fresh.Control != "ending" || fresh.Transcriptions[0].JobID != receipt.Result.CommandID || fresh.Transcriptions[0].Transcript != nil {
		t.Fatal(fresh, e)
	}
	seriesSpeechWire(t, "asr-unknown-ending", fresh)
}
func TestSeriesASRPGDispatchRequiresCommittedJobScopeAndFrozenSource(t *testing.T) {
	for _, name := range []string{"source-hash", "parent-profile", "role-revoked", "spent-proof", "paused-source-tampered"} {
		t.Run(name, func(t *testing.T) {
			f, v, files, receipt := seriesASRFixture(t)
			ctx := context.Background()
			job := receipt.Result.CommandID
			var e error
			switch name {
			case "source-hash":
				_, e = f.s.Pool.Exec(ctx, `UPDATE assets SET sha256=repeat('0',64) WHERE id=(SELECT (source->>'assetId')::uuid FROM transcription_jobs WHERE id=$1)`, job)
			case "parent-profile":
				_, e = f.s.Pool.Exec(ctx, `UPDATE production_plans SET spec=jsonb_set(spec,'{domainProfile,invocationId}',to_jsonb($2::text)) WHERE id=$1`, v.InvocationID, domain.ID())
			case "role-revoked":
				_, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID)
			case "spent-proof":
				_, e = f.s.Pool.Exec(ctx, `UPDATE series_adaptation_invocations SET spent=jsonb_set(spent,'{asrRequests}','0'::jsonb) WHERE invocation_id=$1`, v.InvocationID)
			case "paused-source-tampered":
				seriesControlTest(t, f, v.InvocationID, "pause", "")
				_, e = f.s.Pool.Exec(ctx, `UPDATE transcription_jobs SET source=jsonb_set(source,'{endTick}','40'::jsonb) WHERE id=$1`, job)
			}
			if e != nil {
				t.Fatal(e)
			}
			provider := &seriesSentenceASR{t: t}
			worker := &transcription.Activities{Store: f.s, Assets: files, Gateway: provider, SpoolRoot: t.TempDir()}
			if e = worker.Execute(ctx, job); e != nil {
				t.Fatal(e)
			}
			var state string
			var sent bool
			if e = f.s.Pool.QueryRow(ctx, `SELECT state,request_started_at IS NOT NULL FROM transcription_jobs WHERE id=$1`, job).Scan(&state, &sent); e != nil || state != "failed" || sent || provider.calls != 0 {
				t.Fatal("invalid proof dispatched", state, sent, provider.calls, e)
			}
			got, e := f.s.SeriesAdaptationStepReceipt(ctx, f.p, f.project.ID, f.scope.BranchID, v.InvocationID, receipt.OperationID)
			if e != nil || !reflect.DeepEqual(got, receipt) {
				t.Fatal("dispatch failure changed accepted command", e)
			}
		})
	}
}
