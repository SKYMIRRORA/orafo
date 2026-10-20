package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/transcription"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func TestNarrationSubtitlesPGCompleteActualAdoptedDraftAndMissingLineGate(t *testing.T) {
	f, v, picks, _, calls, provider := narrationCompleteSubtitleFixture(t)
	ctx := context.Background()
	count := len(v.Workspace.Text.Sentences)
	plan, e := f.s.PreviewNarrationSubtitles(ctx, f.p, f.project.ID, f.scope.BranchID, v.InvocationID, v.Revision, v.Plan.SourceDigest, picks)
	if e != nil {
		t.Fatal(e)
	}
	if len(plan.Cues) != 2*count || len(plan.Tracks) != count || plan.OriginalSamples != int64(1000*count) || calls.Load() != int32(count) || provider.calls != count {
		t.Fatal("not complete original voices", plan, calls.Load(), provider.calls)
	}
	srt := data.NarrationSubtitleSRT(plan)
	if strings.Count(srt, " --> ") != 2*count || strings.Contains(srt, "font") || strings.Contains(srt, "noto-") {
		t.Fatal("SRT missing real cues or pretending style")
	}
	missing := picks
	missing.Tracks = missing.Tracks[:len(missing.Tracks)-1]
	if _, e = f.s.PreviewNarrationSubtitles(ctx, f.p, f.project.ID, f.scope.BranchID, v.InvocationID, v.Revision, v.Plan.SourceDigest, missing); e == nil {
		t.Fatal("existing subtitle subset passed")
	}
	// A pause change retains every aligned source byte and only moves later cues.
	first := v.Workspace.Text.Sentences[0].ID
	v, _ = narrationStepApply(t, f, v, domain.NarrationStepOperationV1{Kind: "pause-edit", Pause: &domain.NarrationPauseEditV1{SegmentID: first, PauseAfterMS: 500, Confirmed: true}})
	moved, e := f.s.PreviewNarrationSubtitles(ctx, f.p, f.project.ID, f.scope.BranchID, v.InvocationID, v.Revision, v.Plan.SourceDigest, picks)
	if e != nil {
		t.Fatal(e)
	}
	if moved.Cues[0] != plan.Cues[0] || moved.Cues[2].StartTick != plan.Cues[2].StartTick+500 || moved.Cues[2].SourceStartMS != plan.Cues[2].SourceStartMS || moved.Tracks[1].SHA256 != plan.Tracks[1].SHA256 || provider.calls != count || calls.Load() != int32(count) {
		t.Fatal("pause regenerated or shifted source alignment")
	}
	readSpeech := func() domain.SpeechDocument {
		var raw []byte
		if e := f.s.Pool.QueryRow(ctx, `SELECT document FROM speech_documents WHERE id=$1`, v.Plan.SpeechDocumentID).Scan(&raw); e != nil {
			t.Fatal(e)
		}
		var d domain.SpeechDocument
		if e := json.Unmarshal(raw, &d); e != nil {
			t.Fatal(e)
		}
		return d
	}
	before := readSpeech()
	beforeSource := v.Plan.Source
	segments := []domain.FilmSpeechSegmentEditV1{}
	for _, s := range before.Segments {
		segments = append(segments, domain.FilmSpeechSegmentEditV1{ID: s.ID, Text: s.Text, VoiceVersionID: s.VoiceVersionID, PauseAfterMS: s.PauseAfterMS})
	}
	segments[0].Text += "。这是人工修改后的第一句。"
	op := domain.NarrationStepOperationV1{Kind: "speech-revise", Revise: &domain.NarrationSpeechRevisionV1{Segments: segments, Confirmed: false}}
	if _, e = f.s.PreviewNarrationMethodStep(ctx, f.p, f.project.ID, narrationStepRequest(v, op)); e == nil {
		t.Fatal("unconfirmed local revision passed")
	}
	op.Revise.Confirmed = true
	req := narrationStepRequest(v, op)
	checked, e := f.s.PreviewNarrationMethodStep(ctx, f.p, f.project.ID, req)
	if e != nil {
		t.Fatal(e)
	}
	if checked.SpeechImpact == nil || !reflect.DeepEqual(checked.SpeechImpact.AudioInputChanged, []string{first}) || !reflect.DeepEqual(checked.SpeechImpact.AlignmentNeedsReview, []string{first}) || len(checked.SpeechImpact.RetainedAudio) != count-1 || !checked.SpeechImpact.MixNeedsReview || !checked.SpeechImpact.PackageNeedsReview {
		t.Fatal("local revision did not disclose exact changed line", checked.SpeechImpact)
	}
	if !reflect.DeepEqual(readSpeech(), before) || calls.Load() != int32(count) || provider.calls != count {
		t.Fatal("read-only impact changed original voices")
	}
	v, receipt := narrationStepApply(t, f, v, op)
	after := readSpeech()
	currentVoice, _ := domain.SpeechVoice(after, after.Segments[0].VoiceVersionID)
	if domain.SpeechSelectionCurrent(after.Segments[0], currentVoice) || after.Segments[0].SelectedTakeID != before.Segments[0].SelectedTakeID || !reflect.DeepEqual(after.Segments[1:], before.Segments[1:]) || !reflect.DeepEqual(v.Plan.Source, beforeSource) || v.Workspace.Text.Sentences[0].Text != segments[0].Text {
		t.Fatal("local edit discarded or modified unaffected original records")
	}
	if _, e = f.s.PreviewNarrationSubtitles(ctx, f.p, f.project.ID, f.scope.BranchID, v.InvocationID, v.Revision, v.Plan.SourceDigest, picks); e == nil {
		t.Fatal("old timing accepted for revised spoken content")
	}
	if calls.Load() != int32(count) || provider.calls != count {
		t.Fatal("revision automatically dispatched TTS/ASR")
	}
	got, e := f.s.NarrationMethodStepReceipt(ctx, f.p, f.project.ID, f.scope.BranchID, v.InvocationID, receipt.MessageID)
	if e != nil || !reflect.DeepEqual(got, receipt) {
		t.Fatal("revised command not durably recoverable", e)
	}
	stale, e := f.s.ExecuteNarrationMethodStep(ctx, f.p, f.project.ID, domain.NarrationExecuteStepV1{Plan: checked})
	if (e == nil && stale.State != "rejected") || !reflect.DeepEqual(readSpeech(), after) {
		t.Fatal("stale local edit was not rejected", stale.State, e)
	}
}

func narrationCompleteSubtitleFixture(t *testing.T) (*promptFixture, NarrationMethodInvocationV1, domain.NarrationSubtitleSelectionV1, *assets.Service, *atomic.Int32, *narrationSentenceASR) {
	t.Helper()
	f, v := narrationConfiguredSpeech(t)
	calls := narrationSyntheticSpeech(t, f, false)
	ctx := context.Background()
	files := &assets.Service{Store: f.s, Root: t.TempDir()}
	f.a.Sink = func(c context.Context, r Run, op string, file gateway.Artifact) (string, error) {
		_, take, e := files.RegisterOperationInBranchWithProvenance(c, f.p, r.Scope.ProjectID, r.Scope.BranchID, r.Scope.ObjectIDs[0], op, file.Name, file.MIME, bytes.NewReader(file.Data), domain.Row(file.Provenance))
		return "take:" + take.ID, e
	}
	f.a.LoadAsset = func(c context.Context, s Scope, id string) ([]byte, error) {
		path, e := files.Resolve(c, f.p, id)
		if e != nil {
			return nil, e
		}
		return os.ReadFile(path)
	}
	provider := &narrationSentenceASR{t: t}
	worker := &transcription.Activities{Store: f.s, Assets: files, Gateway: provider, SpoolRoot: t.TempDir()}
	picks := domain.NarrationSubtitleSelectionV1{Style: domain.DefaultCaptionStyle(), Tracks: []domain.NarrationSubtitleTrackSelectionV1{}}
	count := len(v.Workspace.Text.Sentences)
	for i := 0; i < count; i++ {
		req := narrationSoundRequest(t, f, v, i)
		var preview NarrationSoundPreviewV1
		var proof NarrationSoundResultV1
		v, preview, proof = narrationRunSound(t, f, v, req)
		digest, e := domain.NarrationAudioCandidateDigestV1(*proof.Candidate)
		if e != nil {
			t.Fatal(e)
		}
		v, _ = narrationStepApply(t, f, v, domain.NarrationStepOperationV1{Kind: "speech-adopt", Accept: &domain.NarrationAudioAcceptanceV1{OperationID: preview.OperationID, SegmentID: req.Segment.SegmentID, TakeID: proof.Candidate.TakeID, CandidateDigest: digest, Listened: true}})
		var receipt domain.NarrationStepReceiptV1
		v, receipt = narrationStepApply(t, f, v, domain.NarrationStepOperationV1{Kind: "sentence-transcribe", Alignment: &domain.NarrationAlignmentSelectionV1{OperationID: preview.OperationID, SegmentID: req.Segment.SegmentID, TakeID: proof.Candidate.TakeID, CandidateDigest: digest}})
		if e = worker.Execute(ctx, receipt.Result.CommandID); e != nil {
			t.Fatal(e)
		}
		if _, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID}); e != nil {
			t.Fatal(e)
		}
		v, e = f.a.Repo.NarrationMethodInvocation(ctx, f.scope, v.InvocationID)
		if e != nil {
			t.Fatal(e)
		}
		var tr *domain.NarrationMethodTranscriptSnapshotV1
		for _, a := range v.CurrentAlignments {
			if a.Transcript != nil && a.Transcript.ID == receipt.Result.CommandID {
				tr = a.Transcript
			}
		}
		if tr == nil {
			t.Fatal("actual alignment absent")
		}
		// Merely having a transcript must not pass before both human checks.
		unreviewed := picks
		unreviewed.Tracks = append(append([]domain.NarrationSubtitleTrackSelectionV1{}, picks.Tracks...), domain.NarrationSubtitleTrackSelectionV1{SentenceID: req.Segment.SegmentID, Transcript: domain.FilmRevisionRefV1{ID: tr.ID, Revision: tr.Revision}})
		if _, e = f.s.PreviewNarrationSubtitles(ctx, f.p, f.project.ID, f.scope.BranchID, v.InvocationID, v.Revision, v.Plan.SourceDigest, unreviewed); e == nil {
			t.Fatal("incomplete/unreviewed captions passed")
		}
		patches := []domain.TranscriptSegmentPatch{}
		for _, p := range tr.Document.Segments {
			patches = append(patches, domain.TranscriptSegmentPatch{ID: p.ID, ConfirmTiming: true})
		}
		v, _ = narrationStepApply(t, f, v, domain.NarrationStepOperationV1{Kind: "alignment-correct", Edit: &domain.NarrationAlignmentEditV1{Transcript: domain.FilmRevisionRefV1{ID: tr.ID, Revision: tr.Revision}, Patches: patches}})
		speakers := append([]domain.TranscriptSpeaker{}, tr.Document.Speakers...)
		for j := range speakers {
			speakers[j].Confirmed = true
		}
		v, _ = narrationStepApply(t, f, v, domain.NarrationStepOperationV1{Kind: "alignment-speakers", Edit: &domain.NarrationAlignmentEditV1{Transcript: domain.FilmRevisionRefV1{ID: tr.ID, Revision: tr.Revision + 1}, Speakers: speakers}})
		picks.Tracks = append(picks.Tracks, domain.NarrationSubtitleTrackSelectionV1{SentenceID: req.Segment.SegmentID, Transcript: domain.FilmRevisionRefV1{ID: tr.ID, Revision: tr.Revision + 2}})
	}

	return f, v, picks, files, calls, provider
}
