package domain

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestSeriesOptionalCaptionsRequireExplicitChoiceAndEveryOriginalReview(t *testing.T) {
	p, d := seriesSpeechPlanTest(t)
	p.Input.Variants[0].CaptionLanguage = ""
	p.Input.Variants[0].TextLanguage = "zh"
	p.Input.Variants[0].AudioPolicy = "preserve"
	// This is a new admitted fixture, not a mutation of an existing frozen plan.
	var e error
	p, e = CompileSeriesAdaptationInitialPlanV1(p.InvocationID, p.Input, p.Master, p.MaxConcurrent)
	if e != nil {
		t.Fatal(e)
	}
	d.EmbeddedText = "preserve-original"
	fixed, _ := json.Marshal(p)
	old, e := CheckSeriesVariantPlanV1(p, nil, d)
	if e != nil || !old.ReadyForSample {
		t.Fatal(old, e)
	}
	d.AdditionalCaptions = true
	pending, e := CheckSeriesVariantPlanV1(p, nil, d)
	if e != nil || pending.ReadyForSample || len(pending.HumanReviewRequired) != len(d.TargetText) || pending.PlanDigest == old.PlanDigest {
		t.Fatal(pending, e)
	}
	style := DefaultCaptionStyle()
	d.CaptionStyle = &style
	for i, u := range d.TargetText {
		d.Captions = append(d.Captions, SeriesCaptionPlacementV1{UnitID: u.ID, Range: SeriesTimeRangeV1{StartTick: int64(i) * 5000, EndTick: int64(i)*5000 + 3000, Timebase: 1000}})
	}
	ready, e := CheckSeriesVariantPlanV1(p, nil, d)
	if e != nil || !ready.ReadyForSample || !ready.TextMeasurementRequired || SeriesVariantCaptionLanguageV1(p.Input.Variants[0], d) != "zh" {
		t.Fatal(ready, e)
	}
	raw, _ := json.Marshal(d)
	var decoded SeriesVariantDraftV1
	if e = json.Unmarshal(raw, &decoded); e != nil || !reflect.DeepEqual(decoded, d) {
		t.Fatal(e)
	}
	d.AdditionalCaptions = false
	if _, e = CheckSeriesVariantPlanV1(p, nil, d); e == nil {
		t.Fatal("unselected additional captions accepted")
	}
	d.AdditionalCaptions = true
	d.Alignment[0].MeaningConfirmed = false
	stale, e := CheckSeriesVariantPlanV1(p, nil, d)
	if e != nil || stale.ReadyForSample {
		t.Fatal("meaning gate bypassed", stale, e)
	}
	after, _ := json.Marshal(p)
	if string(after) != string(fixed) {
		t.Fatal("original matrix or source mutated")
	}
}

func TestSeriesOptionalCaptionsCannotCancelRequiredCaptionOrInventStaticVideo(t *testing.T) {
	p, d := seriesSpeechPlanTest(t)
	if SeriesVariantCaptionLanguageV1(p.Input.Variants[0], d) != p.Input.Variants[0].CaptionLanguage {
		t.Fatal("fixed caption language changed")
	}
	d.AdditionalCaptions = false
	pending, e := CheckSeriesVariantPlanV1(p, nil, d)
	if e != nil || pending.ReadyForSample {
		t.Fatal("false optional flag canceled required captions", pending, e)
	}
	d.AdditionalCaptions = true
	if _, e = CheckSeriesVariantPlanV1(p, nil, d); e == nil {
		t.Fatal("redundant caption choice accepted")
	}
	p, d = seriesDesignVariantFixture(t)
	d.AdditionalCaptions = true
	if _, e = CheckSeriesVariantPlanV1(p, nil, d); e == nil {
		t.Fatal("static variant pretended to have video captions")
	}
}
