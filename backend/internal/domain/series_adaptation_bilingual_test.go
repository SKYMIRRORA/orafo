package domain

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestSeriesBilingualRetainedPixelsNeedExplicitIndependentLanguageDecision(t *testing.T) {
	p, d := seriesSpeechPlanTest(t)
	before, _ := json.Marshal(p.Master)
	d.EmbeddedText = "preserve-bilingual"
	check, err := CheckSeriesVariantPlanV1(p, nil, d)
	if err != nil || check.ReadyForSample || !slices.Contains(check.HumanReviewRequired, "bilingual-tradeoff") {
		t.Fatal(check, err)
	}
	if _, err = CheckSeriesSpeechTextV1(p, nil, d); err == nil {
		t.Fatal("unacknowledged retained source pixels authorized new speech")
	}
	d.BilingualTradeoffConfirmed = true
	approved, err := CheckSeriesVariantPlanV1(p, nil, d)
	if err != nil || slices.Contains(approved.HumanReviewRequired, "bilingual-tradeoff") || approved.PlanDigest == check.PlanDigest {
		t.Fatal(approved, err)
	}
	if _, err = CheckSeriesSpeechTextV1(p, nil, d); err != nil {
		t.Fatal(err)
	}
	d.EmbeddedTextConfirmed = false
	if _, err = CheckSeriesSpeechTextV1(p, nil, d); err == nil {
		t.Fatal("unreviewed actual embedded text authorized speech")
	}
	d.EmbeddedTextConfirmed = true
	d.EmbeddedText = "preserve-original"
	if _, err = CheckSeriesVariantPlanV1(p, nil, d); err == nil {
		t.Fatal("old whole-language claim was silently relaxed")
	}
	after, _ := json.Marshal(p.Master)
	if string(after) != string(before) {
		t.Fatal("immutable source changed")
	}
}

func TestSeriesBilingualCannotInventAddedLanguageOrRelabelEditableOriginal(t *testing.T) {
	p, d := seriesSpeechPlanTest(t)
	d.EmbeddedText, d.BilingualTradeoffConfirmed = "preserve-bilingual", true
	p.Input.Variants[0].AudioPolicy, p.Input.Variants[0].CaptionLanguage = "preserve", ""
	if _, err := CheckSeriesVariantPlanV1(p, nil, d); err == nil {
		t.Fatal("no added language accepted")
	}
	p, d = seriesSpeechPlanTest(t)
	d.EmbeddedText, d.BilingualTradeoffConfirmed = "preserve-bilingual", true
	p.Input.Variants[0].TextLanguage = p.Input.SourceLanguage
	if _, err := CheckSeriesVariantPlanV1(p, nil, d); err == nil {
		t.Fatal("same-language draft advertised bilingual")
	}
	p, d = seriesDesignVariantFixture(t)
	d.EmbeddedText, d.BilingualTradeoffConfirmed = "preserve-bilingual", true
	if _, err := CheckSeriesVariantPlanV1(p, nil, d); err == nil {
		t.Fatal("editable original pretended to be baked pixels")
	}
}
