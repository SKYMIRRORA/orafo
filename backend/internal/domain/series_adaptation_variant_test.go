package domain

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func seriesDesignVariantFixture(t *testing.T) (SeriesAdaptationInitialPlanV1, SeriesVariantDraftV1) {
	t.Helper()
	input, master := seriesPlanFixture(t)
	d := SeriesDesignDocumentV1{Width: 640, Height: 480, Background: "#ffffff", Elements: []SeriesDesignLayerV1{
		{ID: ID(), Type: "text", X: 20, Y: 20, Width: 600, Height: 150, Opacity: 1, Text: "ORAFO · 原作者信息", FontFamily: "noto-sans-sc-v1", FontSize: 24, FontWeight: 400, LineHeight: 1.2, Color: "#111111"},
		{ID: ID(), Type: "text", X: 20, Y: 200, Width: 600, Height: 150, Opacity: 1, Text: "由作者明确填写的第二项事实", FontFamily: "noto-sans-sc-v1", FontSize: 24, FontWeight: 400, LineHeight: 1.2, Color: "#111111"},
	}}
	hash, e := SeriesDesignDocumentDigestV1(d)
	if e != nil {
		t.Fatal(e)
	}
	source := SeriesMasterSelectionV1{Kind: "design", Design: &SeriesDesignSelectionV1{EntityID: ID(), Revision: 1, DocumentSHA256: hash}}
	master.Selection = source
	master.Program = nil
	master.Assets = []SeriesFrozenAssetV1{}
	master.Fonts = []SeriesFontProofV1{{FontID: "noto-sans-sc-v1", SHA256: strings.Repeat("f", 64)}}
	master.Design = &SeriesDesignSnapshotV1{EntityID: source.Design.EntityID, Revision: 1, Title: "固定原稿", Properties: d, DocumentSHA256: hash}
	input.Source = source
	input.Budget = SeriesAdaptationBudgetV1{MaxBoardRenders: 2, MaxCommands: 20, MaxRedosPerVariant: 1, WallTimeSeconds: 600}
	input.Variants = []SeriesVariantSpecV1{{Key: ID(), Title: "英文图文版", Kind: "graphic", Width: 640, Height: 480, TextLanguage: "en", AudioPolicy: "none", Format: "png", SafeArea: SeriesSafeAreaV1{MinFontPixels: 16}, Specification: SeriesSpecificationV1{Kind: "project-custom", Label: "本次要求", Revision: "1"}}}
	plan, e := CompileSeriesAdaptationInitialPlanV1(ID(), input, master, 1)
	if e != nil {
		t.Fatal(e)
	}
	draft := SeriesVariantDraftV1{SchemaVersion: 1, VariantKey: input.Variants[0].Key, MasterDigest: plan.MasterDigest, TargetText: []SeriesTextUnitV1{}, Alignment: []SeriesAlignmentLinkV1{}, Omitted: []SeriesOmittedUnitV1{}, Pieces: []SeriesTimePieceV1{}, Visuals: []SeriesPieceVisualV1{}, Captions: []SeriesCaptionPlacementV1{}, EmbeddedText: "editable-only", EmbeddedTextConfirmed: true, Board: &SeriesDesignDocumentV1{Width: 640, Height: 480, Background: d.Background, Elements: append([]SeriesDesignLayerV1{}, d.Elements...)}}
	texts := []string{"ORAFO · Information explicitly provided by the author", "A second fact provided by the author"}
	draft.Board.Elements = []SeriesDesignLayerV1{}
	for i, source := range plan.TextUnits {
		u := SeriesTextUnitV1{ID: source.Unit.ID, Revision: 1, Text: texts[i], TextSHA256: ScriptHash(texts[i])}
		draft.TargetText = append(draft.TargetText, u)
		draft.Alignment = append(draft.Alignment, SeriesAlignmentLinkV1{ID: ID(), Source: []SeriesUnitRefV1{{ID: source.Unit.ID, Revision: source.Unit.Revision, TextSHA256: source.Unit.TextSHA256}}, Target: []SeriesUnitRefV1{{ID: u.ID, Revision: u.Revision, TextSHA256: u.TextSHA256}}, MeaningConfirmed: true})
		for _, layer := range d.Elements {
			if layer.ID == u.ID {
				layer.Text = u.Text
				draft.Board.Elements = append(draft.Board.Elements, layer)
			}
		}
	}
	return plan, draft
}
func TestSeriesAdaptationVariantTextChangeInvalidatesOnlyItsExactHumanAlignment(t *testing.T) {
	p, d := seriesDesignVariantFixture(t)
	before, _ := json.Marshal(p)
	checked, e := CheckSeriesVariantPlanV1(p, []SeriesProtectionV1{}, d)
	if e != nil || !checked.ReadyForSample || !checked.TextMeasurementRequired || !checked.GeometryChecked {
		t.Fatal(checked, e)
	}
	d.TargetText[0].Text = "ORAFO · An explicit revised translation"
	d.TargetText[0].Revision++
	d.TargetText[0].TextSHA256 = ScriptHash(d.TargetText[0].Text)
	d.Board.Elements[0].Text = d.TargetText[0].Text
	changed, e := CheckSeriesVariantPlanV1(p, []SeriesProtectionV1{}, d)
	if e != nil || changed.ReadyForSample || !reflect.DeepEqual(changed.HumanReviewRequired, []string{d.Alignment[0].ID}) || changed.PlanDigest == checked.PlanDigest {
		t.Fatal(changed, e)
	}
	if !d.Alignment[1].MeaningConfirmed {
		t.Fatal("unrelated approved group changed")
	}
	after, _ := json.Marshal(p)
	if string(after) != string(before) {
		t.Fatal("variant edit mutated master")
	}
}
func TestSeriesAdaptationVariantOmissionRequiresExplicitReasonAndCannotDeleteLiteralProtection(t *testing.T) {
	p, d := seriesDesignVariantFixture(t)
	omitted := p.TextUnits[1].Unit
	d.TargetText = d.TargetText[:1]
	d.Alignment = d.Alignment[:1]
	d.Board.Elements = d.Board.Elements[:1]
	check, e := CheckSeriesVariantPlanV1(p, []SeriesProtectionV1{}, d)
	if e != nil || check.ReadyForSample || !reflect.DeepEqual(check.HumanReviewRequired, []string{omitted.ID}) {
		t.Fatal(check, e)
	}
	d.Omitted = []SeriesOmittedUnitV1{{Unit: SeriesUnitRefV1{ID: omitted.ID, Revision: omitted.Revision, TextSHA256: omitted.TextSHA256}, Reason: "作者明确决定此封面省略次要说明，完整版保留", Confirmed: true}}
	check, e = CheckSeriesVariantPlanV1(p, []SeriesProtectionV1{}, d)
	if e != nil || !check.ReadyForSample {
		t.Fatal(check, e)
	}
	id := ID()
	rules := []SeriesProtectionV1{{ID: id, Kind: "literal-text", VariantKeys: []string{d.VariantKey}, Reason: "第二条为必须保留事实", Literal: &SeriesLiteralProtectionV1{ID: id, SourceUnitID: omitted.ID, Literal: omitted.Text}}}
	if _, e = CheckSeriesVariantPlanV1(p, rules, d); e == nil {
		t.Fatal("human omission overrode hard literal protection")
	}
}
func TestSeriesAdaptationVideoFramePlanGetsDistinctImmutableSourceAndNoImaginedAsset(t *testing.T) {
	input, m := seriesPlanFixture(t)
	v := input.Variants[0]
	v.Kind = "cover"
	v.Width = 1280
	v.Height = 720
	v.DurationMS = 0
	v.CaptionLanguage = ""
	v.AudioPolicy = "none"
	v.TextLanguage = "zh"
	v.Format = "png"
	input.Variants = []SeriesVariantSpecV1{v}
	input.Budget = SeriesAdaptationBudgetV1{MaxBoardRenders: 2, MaxCommands: 20, WallTimeSeconds: 600}
	p, e := CompileSeriesAdaptationInitialPlanV1(ID(), input, m, 1)
	if e != nil {
		t.Fatal(e)
	}
	tick := int64(1000)
	visual := DefaultClipVisual()
	d := SeriesVariantDraftV1{SchemaVersion: 1, VariantKey: v.Key, MasterDigest: p.MasterDigest, TargetText: []SeriesTextUnitV1{}, Alignment: []SeriesAlignmentLinkV1{}, Omitted: []SeriesOmittedUnitV1{}, Pieces: []SeriesTimePieceV1{}, Visuals: []SeriesPieceVisualV1{}, Captions: []SeriesCaptionPlacementV1{}, FrameTick: &tick, FrameVisual: &visual, EmbeddedText: "preserve-original", EmbeddedTextConfirmed: true}
	id, e := SeriesFrameAssetIdentityV1(p, d, v)
	if e != nil {
		t.Fatal(e)
	}
	d.Board = &SeriesDesignDocumentV1{Width: v.Width, Height: v.Height, Background: "#111111", Elements: []SeriesDesignLayerV1{{ID: SeriesAdaptationDerivedIDV1(p.InvocationID, "frame-layer", v.Key), Type: "image", Width: float64(v.Width), Height: float64(v.Height), Opacity: 1, AssetID: id}}}
	checked, e := CheckSeriesVariantPlanV1(p, []SeriesProtectionV1{}, d)
	if e != nil || !checked.ReadyForSample {
		t.Fatal(checked, e)
	}
	tick = 2000
	other, e := SeriesFrameAssetIdentityV1(p, d, v)
	if e != nil || other == id {
		t.Fatal("new frame reused old immutable source", e)
	}
	if _, e = CheckSeriesVariantPlanV1(p, []SeriesProtectionV1{}, d); e == nil {
		t.Fatal("old frame asset authorized new frame")
	}
	d.Board.Elements[0].AssetID = other
	if _, e = CheckSeriesVariantPlanV1(p, []SeriesProtectionV1{}, d); e != nil {
		t.Fatal(e)
	}
	d.Board.Elements[0].AssetID = ID()
	if _, e = CheckSeriesVariantPlanV1(p, []SeriesProtectionV1{}, d); e == nil {
		t.Fatal("arbitrary asset injected as actual frame")
	}
}
