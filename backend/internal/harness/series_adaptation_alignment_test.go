package harness

import (
	"bytes"
	"context"
	"orafo/internal/domain"
	"orafo/internal/transcription"
	"reflect"
	"testing"
)

func TestSeriesAlignmentPGOriginalPartsExplicitTimingAndNoNewProvider(t *testing.T) {
	f, v, files, asr := seriesASRFixture(t)
	ctx := context.Background()
	provider := &seriesSentenceASR{t: t}
	worker := &transcription.Activities{Store: f.s, Assets: files, Gateway: provider, SpoolRoot: t.TempDir()}
	if e := worker.Execute(ctx, asr.Result.CommandID); e != nil {
		t.Fatal(e)
	}
	if _, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID}); e != nil {
		t.Fatal(e)
	}
	v, e := f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	if len(v.Transcriptions) != 1 || v.Transcriptions[0].Transcript == nil {
		t.Fatal("original ASR did not return transcript", v.Transcriptions)
	}
	other, master := marshal(v.Variants[1]), marshal(v.Plan.Master)
	original := *v.Transcriptions[0].Transcript
	second := marshal(original.Document.Segments[1])
	text := "作者回听后改正的原话"
	edit := domain.SeriesAlignmentEditV1{JobID: original.ID, TranscriptRevision: original.Revision, Patches: []domain.TranscriptSegmentPatch{{ID: original.Document.Segments[0].ID, Text: &text, ConfirmTiming: true}}, Reason: "作者回听并确认第一段源时间"}
	v, receipt := seriesSpeechApplyTest(t, f, v, domain.SeriesSpeechOperationV1{Kind: "alignment-correct", Alignment: &edit})
	tr := v.Transcriptions[0].Transcript
	if tr.Revision != original.Revision+1 || tr.Document.Segments[0].Text != text || tr.Document.Segments[0].Alignment != "human_checked" || !bytes.Equal(second, marshal(tr.Document.Segments[1])) || tr.Source != original.Source || provider.calls != 1 {
		t.Fatal("correction invented approval/source/request", tr, provider.calls)
	}
	seriesSpeechWire(t, "alignment-confirmed", v)
	// An old revision, another transcript or another part cannot be substituted.
	for _, kind := range []string{"stale-revision", "foreign-transcript", "foreign-part", "outside-range", "unconfirmed-time"} {
		bad := edit
		bad.TranscriptRevision = tr.Revision
		bad.Patches = append([]domain.TranscriptSegmentPatch(nil), edit.Patches...)
		switch kind {
		case "stale-revision":
			bad.TranscriptRevision = original.Revision
		case "foreign-transcript":
			bad.JobID = domain.ID()
		case "foreign-part":
			bad.Patches[0].ID = domain.ID()
		case "outside-range":
			end := int64(42)
			bad.Patches[0].EndTick = &end
		case "unconfirmed-time":
			end := int64(19)
			bad.Patches[0].EndTick = &end
			bad.Patches[0].ConfirmTiming = false
		}
		if _, err := f.s.PreviewSeriesAdaptationStep(f.a.Repo.seriesSourceContext(ctx), f.p, f.project.ID, seriesSpeechRequest(v, domain.SeriesSpeechOperationV1{Kind: "alignment-correct", Alignment: &bad})); err == nil {
			t.Fatal(kind, "accepted")
		}
	}
	// Text edits are valid without falsely retaining a saved human timing mark.
	text = "再次改字，尚未回听"
	edit.TranscriptRevision = tr.Revision
	edit.Patches = []domain.TranscriptSegmentPatch{{ID: tr.Document.Segments[0].ID, Text: &text}}
	v, _ = seriesSpeechApplyTest(t, f, v, domain.SeriesSpeechOperationV1{Kind: "alignment-correct", Alignment: &edit})
	tr = v.Transcriptions[0].Transcript
	if tr.Document.Segments[0].Alignment != "text_changed" || !bytes.Equal(second, marshal(tr.Document.Segments[1])) {
		t.Fatal("edited draft borrowed old approval", tr)
	}
	seriesSpeechWire(t, "alignment-text-pending", v)
	// Explicit timing uses the actual segment's fixed audio range. No new ASR.
	start, end := int64(2), int64(19)
	edit.TranscriptRevision = tr.Revision
	edit.Patches = []domain.TranscriptSegmentPatch{{ID: tr.Document.Segments[0].ID, StartTick: &start, EndTick: &end, ConfirmTiming: true}}
	v, _ = seriesSpeechApplyTest(t, f, v, domain.SeriesSpeechOperationV1{Kind: "alignment-correct", Alignment: &edit})
	tr = v.Transcriptions[0].Transcript
	if tr.Document.Segments[0].StartTick != 2 || tr.Document.Segments[0].EndTick != 19 || tr.Document.Segments[0].Alignment != "human_checked" || v.Usage.ASRRequests != 1 || provider.calls != 1 || !bytes.Equal(other, marshal(v.Variants[1])) || !bytes.Equal(master, marshal(v.Plan.Master)) {
		t.Fatal("timing lost original scope", tr, v.Usage, provider.calls)
	}
	got, e := f.s.SeriesAdaptationStepReceipt(ctx, f.p, f.project.ID, f.scope.BranchID, v.InvocationID, receipt.OperationID)
	if e != nil || !reflect.DeepEqual(got, receipt) {
		t.Fatal("later edits changed original receipt", e)
	}
	seriesSpeechWire(t, "alignment-timed", v)
}
