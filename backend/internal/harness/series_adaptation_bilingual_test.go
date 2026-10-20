package harness

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"orafo/internal/domain"
)

// Original PG actions and speech-plan gate, with a synthetic immutable media
// fixture. This is contract coverage, not real translation or user listening.
func TestSeriesBilingualPGExplicitReviewOriginalReceiptAndSpeechAdmission(t *testing.T) {
	f, v := seriesSpeechConfiguredFixture(t, func(_ *promptFixture, in *SeriesAdaptationRequestV1) {
		in.Input.Variants[0].TextLanguage, in.Input.Variants[0].CaptionLanguage = "en", "en"
	})
	ctx := f.a.Repo.seriesSourceContext(context.Background())
	master, _ := json.Marshal(v.Plan.Master)
	d := *v.Variants[0].Draft
	d.EmbeddedText, d.BilingualTradeoffConfirmed = "preserve-bilingual", false
	for i := range d.TargetText {
		d.TargetText[i].Text = []string{"The author's first sentence.", "The author's second sentence."}[i]
		d.TargetText[i].Revision++
		d.TargetText[i].TextSHA256 = domain.ScriptHash(d.TargetText[i].Text)
		ref := domain.SeriesUnitRefV1{ID: d.TargetText[i].ID, Revision: d.TargetText[i].Revision, TextSHA256: d.TargetText[i].TextSHA256}
		d.Alignment[i].Target = []domain.SeriesUnitRefV1{ref}
	}
	save := seriesTestAction(v, "variant-save")
	save.VariantKey, save.ExpectedVariantRevision, save.Draft = d.VariantKey, v.Variants[0].Revision, &d
	v = seriesApplyTest(t, f, save)
	seriesSpeechWire(t, "pending-bilingual", v)
	if !slices.Contains(v.Variants[0].Check.HumanReviewRequired, "bilingual-tradeoff") {
		t.Fatal("missing tradeoff disappeared")
	}
	request := seriesSpeechRequest(v, domain.SeriesSpeechOperationV1{Kind: "output-create"})
	if _, err := f.s.PreviewSeriesAdaptationStep(ctx, f.p, f.project.ID, request); err == nil {
		t.Fatal("unconfirmed bilingual speech admitted")
	}
	d.BilingualTradeoffConfirmed = true
	save = seriesTestAction(v, "variant-save")
	save.VariantKey, save.ExpectedVariantRevision, save.Draft = d.VariantKey, v.Variants[0].Revision, &d
	v = seriesApplyTest(t, f, save)
	replay, err := f.a.Repo.ApplySeriesAdaptationAction(ctx, f.scope, save)
	if err != nil || replay.State != "applied" {
		t.Fatal(replay, err)
	}
	read, err := f.a.Repo.SeriesAdaptationActionReceipt(ctx, f.scope, v.InvocationID, save.OperationID)
	if err != nil || !reflect.DeepEqual(read, replay) {
		t.Fatal("original receipt changed", err)
	}
	if !v.Variants[0].Draft.BilingualTradeoffConfirmed || v.Variants[0].Draft.EmbeddedText != "preserve-bilingual" {
		t.Fatal("server lost the explicit retained-language scope")
	}
	v, receipt := seriesSpeechApplyTest(t, f, v, domain.SeriesSpeechOperationV1{Kind: "output-create"})
	if receipt.State != "applied" {
		t.Fatal(receipt)
	}
	after, _ := json.Marshal(v.Plan.Master)
	if string(master) != string(after) {
		t.Fatal("bilingual action changed original master")
	}
	seriesSpeechWire(t, "confirmed-bilingual", v)
}
