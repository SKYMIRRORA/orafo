package harness

import (
	"context"
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
	"testing"
)

func TestSeriesOptionalCaptionsPGSavedReceiptOriginalTimelineAndInvalidation(t *testing.T) {
	f, v := seriesSpeechConfiguredFixture(t, func(_ *promptFixture, in *SeriesAdaptationRequestV1) {
		in.Input.Variants[0].CaptionLanguage = ""
		in.Input.Variants[0].TextLanguage = "zh"
		in.Input.Variants[0].AudioPolicy = "preserve"
	})
	ctx := f.a.Repo.seriesSourceContext(context.Background())
	frozen, _ := json.Marshal(v.Plan)
	d := *v.Variants[0].Draft
	d.AdditionalCaptions = true
	d.EmbeddedText = "preserve-original"
	style := domain.DefaultCaptionStyle()
	d.CaptionStyle = &style
	for i, u := range d.TargetText {
		d.Captions = append(d.Captions, domain.SeriesCaptionPlacementV1{UnitID: u.ID, Range: domain.SeriesTimeRangeV1{StartTick: int64(i) * 2000, EndTick: int64(i)*2000 + 1500, Timebase: 1000}})
	}
	save := seriesTestAction(v, "variant-save")
	save.VariantKey = d.VariantKey
	save.ExpectedVariantRevision = v.Variants[0].Revision
	save.Draft = &d
	v = seriesApplyTest(t, f, save)
	replay, e := f.a.Repo.ApplySeriesAdaptationAction(ctx, f.scope, save)
	if e != nil || replay.State != "applied" {
		t.Fatal(replay, e)
	}
	read, e := f.a.Repo.SeriesAdaptationActionReceipt(ctx, f.scope, v.InvocationID, save.OperationID)
	if e != nil || !reflect.DeepEqual(replay, read) {
		t.Fatal("original receipt differs", e)
	}
	if !v.Variants[0].Check.ReadyForSample || !v.Variants[0].Draft.AdditionalCaptions {
		t.Fatal(v.Variants[0])
	}
	confirm := seriesTestAction(v, "variant-confirm")
	confirm.VariantKey = d.VariantKey
	confirm.ExpectedVariantRevision = v.Variants[0].Revision
	confirm.ExpectedDraftDigest = v.Variants[0].Check.PlanDigest
	v = seriesApplyTest(t, f, confirm)
	snap, _, e := data.BuildSeriesVideoSourceProjectV1(v.Plan, v.Workspace.Protections, *v.Variants[0].Draft)
	if e != nil || len(snap.Captions) != len(d.TargetText) {
		t.Fatal("actual editable subtitles missing", e)
	}
	for i, c := range snap.Captions {
		if domain.String(c, "text") != d.TargetText[i].Text || int64(domain.Number(c, "startTick")) != d.Captions[i].Range.StartTick || int64(domain.Number(c, "endTick")) != d.Captions[i].Range.EndTick {
			t.Fatal("source subtitle identity or time differs", c)
		}
	}
	seriesSpeechWire(t, "optional-caption-source", snap)
	accepted := v.Variants[0].AcceptedPlanDigest
	d.Captions[0].Range.EndTick -= 100
	save = seriesTestAction(v, "variant-save")
	save.VariantKey = d.VariantKey
	save.ExpectedVariantRevision = v.Variants[0].Revision
	save.Draft = &d
	v = seriesApplyTest(t, f, save)
	if v.Variants[0].Check.PlanDigest == accepted || v.Variants[0].AcceptedPlanDigest != "" {
		t.Fatal("changed timing kept old approval")
	}
	after, _ := json.Marshal(v.Plan)
	if string(frozen) != string(after) || v.Plan.Input.Variants[0].CaptionLanguage != "" {
		t.Fatal("original frozen matrix changed")
	}
	if f.calls.Load() != 0 {
		t.Fatal("local caption edit invoked provider")
	}
	seriesSpeechWire(t, "optional-caption-saved", v)
}
