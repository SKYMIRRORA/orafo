package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func seriesPlanFixture(t *testing.T) (SeriesAdaptationInputV1, SeriesFrozenMasterV1) {
	t.Helper()
	p := SeriesScopeV1{WorkspaceID: ID(), ProjectID: ID(), BranchID: ID(), ActorID: ID()}
	a := SeriesAssetPinV1{AssetID: ID(), ProjectID: p.ProjectID, SHA256: strings.Repeat("a", 64), Size: 600, MIMEType: "video/mp4", Name: "actual source"}
	s := SeriesMasterSelectionV1{Kind: "media", Media: &SeriesMediaSelectionV1{EntityID: ID(), EntityRevision: 1, TakeID: ID(), TakeRevision: 1, AssetID: a.AssetID, SHA256: a.SHA256, Range: SeriesTimeRangeV1{EndTick: 30000, Timebase: 1000}}}
	m := SeriesFrozenMasterV1{SchemaVersion: 1, Kind: "series-adaptation-master", Scope: p, Selection: s, Fonts: []SeriesFontProofV1{}, Assets: []SeriesFrozenAssetV1{{Pin: a, Proof: SeriesAssetProofV1{AssetSHA256: a.SHA256, Size: a.Size, Streams: []RenderStream{{Index: 0, Type: "video", Codec: "h264", Width: 1280, Height: 720, Timebase: RenderRational{Numerator: 1, Denominator: 1000}, DurationPTS: 30000}}}}}}
	v := SeriesVariantSpecV1{Key: ID(), Title: "明确20秒英文字幕版", Kind: "video", Width: 720, Height: 1280, DurationMS: 20000, TextLanguage: "en", CaptionLanguage: "en", AudioPolicy: "preserve", Format: "mp4", SafeArea: SeriesSafeAreaV1{MinFontPixels: 16}, Specification: SeriesSpecificationV1{Kind: "project-custom", Label: "本次交付", Revision: "r1"}}
	in := SeriesAdaptationInputV1{SchemaVersion: 1, Goal: "作者明确保留原声", SourceLanguage: "zh", Source: s, Variants: []SeriesVariantSpecV1{v}, Budget: SeriesAdaptationBudgetV1{MaxVideoMilliseconds: 40000, MaxCommands: 30, MaxRedosPerVariant: 1, WallTimeSeconds: 600}}
	return in, m
}
func TestSeriesAdaptationPlanFixedIdentityIndependentBudgetAndOwnedInputs(t *testing.T) {
	in, m := seriesPlanFixture(t)
	id := ID()
	plan, e := CompileSeriesAdaptationInitialPlanV1(id, in, m, 2)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(plan)
	if len(plan.TextUnits) != 0 {
		t.Fatal("flat media invented source manuscript")
	}
	again, e := CompileSeriesAdaptationInitialPlanV1(id, in, m, 2)
	if e != nil || again.Digest != plan.Digest || again.Variants[0].OutputEntityID != plan.Variants[0].OutputEntityID {
		t.Fatal("unstable output identity")
	}
	in.Variants[0].Title = "later edit"
	m.Assets[0].Proof.Streams[0].Width = 99
	now, _ := json.Marshal(plan)
	if string(raw) != string(now) {
		t.Fatal("caller mutated frozen initial plan")
	}
	in.Budget.MaxVideoMilliseconds = 19999
	if _, e = CompileSeriesAdaptationInitialPlanV1(id, in, plan.Master, 2); e == nil {
		t.Fatal("render budget did not cover included version")
	}
	in.Budget.MaxVideoMilliseconds = 40000
	in.Budget.MaxOutputTokens = 100
	if _, e = CompileSeriesAdaptationInitialPlanV1(id, in, plan.Master, 2); e == nil {
		t.Fatal("tokens without explicit request budget")
	}
	in.Budget.MaxOutputTokens = 0
	in.Variants[0].AudioPolicy = "dub"
	if _, e = CompileSeriesAdaptationInitialPlanV1(id, in, plan.Master, 2); e == nil {
		t.Fatal("dub implicit paid authorization")
	}
}
func TestSeriesAdaptationLiteralCannotHideInUnrelatedTarget(t *testing.T) {
	u := func(text string) SeriesTextUnitV1 {
		return SeriesTextUnitV1{ID: ID(), Revision: 1, Text: text, TextSHA256: ScriptHash(text)}
	}
	a, b := u("ORAFO 营业时间由作者原文决定"), u("第二句")
	x, y := u("The opening hours follow the source."), u("ORAFO unrelated sentence")
	ref := func(v SeriesTextUnitV1) SeriesUnitRefV1 {
		return SeriesUnitRefV1{ID: v.ID, Revision: v.Revision, TextSHA256: v.TextSHA256}
	}
	links := []SeriesAlignmentLinkV1{{ID: ID(), Source: []SeriesUnitRefV1{ref(a)}, Target: []SeriesUnitRefV1{ref(x)}, MeaningConfirmed: true}, {ID: ID(), Source: []SeriesUnitRefV1{ref(b)}, Target: []SeriesUnitRefV1{ref(y)}, MeaningConfirmed: true}}
	rules := []SeriesLiteralProtectionV1{{ID: ID(), SourceUnitID: a.ID, Literal: "ORAFO"}}
	if e := CheckSeriesLiteralProtectionsV1([]SeriesTextUnitV1{a, b}, []SeriesTextUnitV1{x, y}, links, rules); e == nil {
		t.Fatal("unrelated target bypassed protection")
	}
	x.Text = "ORAFO: The opening hours follow the source."
	x.Revision++
	x.TextSHA256 = ScriptHash(x.Text)
	links[0].Target[0] = ref(x)
	if e := CheckSeriesLiteralProtectionsV1([]SeriesTextUnitV1{a, b}, []SeriesTextUnitV1{x, y}, links, rules); e != nil {
		t.Fatal(e)
	}
	if e := CheckSeriesLiteralProtectionsV1([]SeriesTextUnitV1{a, b}, []SeriesTextUnitV1{x, y}, links[1:], rules); e == nil {
		t.Fatal("omitted protected group")
	}
}
