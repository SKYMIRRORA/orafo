package domain

import (
	"encoding/json"
	"testing"
)

func seriesSpeechPlanTest(t *testing.T) (SeriesAdaptationInitialPlanV1, SeriesVariantDraftV1) {
	t.Helper()
	in, master := seriesPlanFixture(t)
	in.Source.Media.Text = &SeriesMediaTextSelectionV1{Kind: "manuscript", Manuscript: &SeriesManuscriptV1{Text: "原话一\n原话二", Confirmed: true}}
	master.Selection = in.Source
	in.Variants[0].AudioPolicy = "dub"
	in.Budget.MaxSpeechRequests = 2
	in.Budget.MaxSpeechMilliseconds = 20000
	in.Budget.MaxASRRequests = 2
	in.Budget.MaxASRMilliseconds = 20000
	p, e := CompileSeriesAdaptationInitialPlanV1(ID(), in, master, 1)
	if e != nil {
		t.Fatal(e)
	}
	piece := SeriesTimePieceV1{ID: ID(), Source: SeriesTimeRangeV1{EndTick: 20000, Timebase: 1000}, Target: SeriesTimeRangeV1{EndTick: 20000, Timebase: 1000}}
	d := SeriesVariantDraftV1{SchemaVersion: 1, VariantKey: in.Variants[0].Key, MasterDigest: p.MasterDigest, TargetText: []SeriesTextUnitV1{}, Alignment: []SeriesAlignmentLinkV1{}, Omitted: []SeriesOmittedUnitV1{}, Pieces: []SeriesTimePieceV1{piece}, Visuals: []SeriesPieceVisualV1{{PieceID: piece.ID, Visual: DefaultClipVisual()}}, Captions: []SeriesCaptionPlacementV1{}, EmbeddedText: "none-observed", EmbeddedTextConfirmed: true, AudioTradeoffConfirmed: true}
	for _, unit := range p.TextUnits {
		u := unit.Unit
		d.TargetText = append(d.TargetText, u)
		ref := SeriesUnitRefV1{ID: u.ID, Revision: u.Revision, TextSHA256: u.TextSHA256}
		d.Alignment = append(d.Alignment, SeriesAlignmentLinkV1{ID: ID(), Source: []SeriesUnitRefV1{ref}, Target: []SeriesUnitRefV1{ref}, MeaningConfirmed: true})
	}
	return p, d
}
func TestSeriesSpeechRequiresHumanTextButDoesNotInventSubtitleTiming(t *testing.T) {
	p, d := seriesSpeechPlanTest(t)
	check, e := CheckSeriesVariantPlanV1(p, []SeriesProtectionV1{}, d)
	if e != nil || check.ReadyForSample || len(check.HumanReviewRequired) != 2 {
		t.Fatal("missing subtitle timing must remain pending", check, e)
	}
	if digest, e := CheckSeriesSpeechTextV1(p, []SeriesProtectionV1{}, d); e != nil || digest != check.PlanDigest {
		t.Fatal("reviewed speech unnecessarily depended on future timing", e)
	}
	d.Alignment[0].MeaningConfirmed = false
	if _, e := CheckSeriesSpeechTextV1(p, []SeriesProtectionV1{}, d); e == nil {
		t.Fatal("unreviewed translation became spoken source")
	}
	d.Alignment[0].MeaningConfirmed = true
	d.TargetText[0].Text = "changed"
	d.TargetText[0].TextSHA256 = ScriptHash("changed")
	d.TargetText[0].Revision++
	if _, e := CheckSeriesSpeechTextV1(p, []SeriesProtectionV1{}, d); e == nil {
		t.Fatal("stale human review survived edit")
	}
}
func TestSeriesSpeechStrictSingleOperationAndOriginalZeroVersion(t *testing.T) {
	v := VoiceVersion{ID: ID(), RoleID: ID(), Name: "本版声线", Provider: "dashscope", Model: "qwen3-tts-flash", Voice: "Cherry", Language: "Chinese"}
	for _, op := range []SeriesSpeechOperationV1{{Kind: "output-create"}, {Kind: "initialize"}, {Kind: "voice-create", Voice: &v}, {Kind: "save", Segments: []FilmSpeechSegmentEditV1{{ID: ID(), Text: "作者原话", VoiceVersionID: v.ID, PauseAfterMS: 5000}}}} {
		raw, _ := json.Marshal(op)
		var got SeriesSpeechOperationV1
		if e := json.Unmarshal(raw, &got); e != nil {
			t.Fatal(string(raw), e)
		}
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		m["otherEntityId"] = ID()
		raw, _ = json.Marshal(m)
		if e := json.Unmarshal(raw, &got); e == nil {
			t.Fatal("extra cross-scope field accepted")
		}
	}
	v.Version = 1
	if e := (SeriesSpeechOperationV1{Kind: "voice-create", Voice: &v}).Validate(); e == nil {
		t.Fatal("caller supplied saved version")
	}
	op := SeriesSpeechOperationV1{Kind: "save", Segments: []FilmSpeechSegmentEditV1{{ID: ID(), Text: "原话", VoiceVersionID: v.ID, PauseAfterMS: 5001}}}
	if e := op.Validate(); e == nil {
		t.Fatal("pause boundary accepted")
	}
}
