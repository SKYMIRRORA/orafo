package domain

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"
)

const seriesTestA = "15000000-0000-4000-8000-000000000001"
const seriesTestB = "15000000-0000-4000-8000-000000000002"

func seriesRanges() (SeriesTimeRangeV1, []SeriesTimePieceV1) {
	return SeriesTimeRangeV1{0, 30000, 1000}, []SeriesTimePieceV1{{seriesTestA, SeriesTimeRangeV1{0, 12000, 1000}, SeriesTimeRangeV1{0, 12000, 1000}, false}, {seriesTestB, SeriesTimeRangeV1{22000, 30000, 1000}, SeriesTimeRangeV1{12000, 20000, 1000}, false}}
}
func TestSeriesAdaptationActualCutMappingNotGlobalOffset(t *testing.T) {
	m, p := seriesRanges()
	for _, v := range []struct{ target, source int64 }{{8400, 8400}, {12000, 22000}, {14500, 24500}, {20000, 30000}} {
		got, e := SeriesTargetToSourceV1(m, 20000, p, v.target)
		if e != nil || got.Tick.Numerator != v.source || got.Tick.Denominator != 1 {
			t.Fatal(v, got, e)
		}
	}
	out, e := SeriesSourceToTargetsV1(m, 20000, p, 18000)
	if e != nil || len(out) != 0 {
		t.Fatal("omitted original acquired a fake target", out, e)
	}
}
func TestSeriesAdaptationProtectedIntervalFullCoverage(t *testing.T) {
	m, p := seriesRanges()
	if e := CheckSeriesProtectedIntervalsV1(m, 20000, p, []SeriesTimeRangeV1{{22000, 30000, 1000}}); e != nil {
		t.Fatal(e)
	}
	if e := CheckSeriesProtectedIntervalsV1(m, 20000, p, []SeriesTimeRangeV1{{11999, 22001, 1000}}); e == nil {
		t.Fatal("one frame intersection bypassed protected content")
	}
	p[1].Source.StartTick++
	p[1].RateChangeConfirmed = true
	if e := CheckSeriesProtectedIntervalsV1(m, 20000, p, []SeriesTimeRangeV1{{22000, 30000, 1000}}); e == nil {
		t.Fatal("one ms protected gap accepted")
	}
}
func TestSeriesAdaptationRepeatedAndReorderedSource(t *testing.T) {
	m, p := seriesRanges()
	p[0].Source = SeriesTimeRangeV1{22000, 30000, 1000}
	p[0].Target = SeriesTimeRangeV1{0, 8000, 1000}
	p[1].Source = SeriesTimeRangeV1{22000, 30000, 1000}
	p[1].Target = SeriesTimeRangeV1{8000, 16000, 1000}
	out, e := SeriesSourceToTargetsV1(m, 16000, p, 24000)
	if e != nil || len(out) != 2 || out[0].Tick.Numerator != 2000 || out[1].Tick.Numerator != 10000 {
		t.Fatal(out, e)
	}
}
func TestSeriesAdaptationTimeGapOverlapRateAndLargeOffset(t *testing.T) {
	m, p := seriesRanges()
	p[1].Target.StartTick++
	if e := ValidateSeriesTimeMapV1(m, 20000, p); e == nil {
		t.Fatal("unexplained gap")
	}
	_, p = seriesRanges()
	p[1].Target.StartTick--
	if e := ValidateSeriesTimeMapV1(m, 20000, p); e == nil {
		t.Fatal("overlap")
	}
	_, p = seriesRanges()
	p[1].Source.StartTick++
	if e := ValidateSeriesTimeMapV1(m, 20000, p); e == nil {
		t.Fatal("implicit rate change")
	}
	offset := int64(math.MaxInt64 - 30000)
	m.StartTick += offset
	m.EndTick += offset
	for i := range p {
		p[i].Source.StartTick += offset
		p[i].Source.EndTick += offset
	}
	p[1].RateChangeConfirmed = true
	v, e := SeriesTargetToSourceV1(m, 20000, p, 12000)
	if e != nil || v.Tick.Numerator != offset+22001 || v.Tick.Denominator != 1 {
		t.Fatal(v, e)
	}
}
func seriesVariant() SeriesVariantSpecV1 {
	return SeriesVariantSpecV1{Key: seriesTestA, Title: "原声＋英文字幕", Kind: "video", Width: 1080, Height: 1920, DurationMS: 20000, TextLanguage: "en", CaptionLanguage: "en", AudioPolicy: "preserve", Format: "mp4", SafeArea: SeriesSafeAreaV1{800, 600, 1200, 600, 32}, Specification: SeriesSpecificationV1{Kind: "project-custom", Label: "作者自定", Revision: "1"}}
}
func TestSeriesAdaptationMatrixSeparatesLanguageAudioAndMembership(t *testing.T) {
	v := seriesVariant()
	if e := ValidateSeriesMatrixV1([]SeriesVariantSpecV1{v}); e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(v)
	var got SeriesVariantSpecV1
	if e := json.Unmarshal(raw, &got); e != nil || !reflect.DeepEqual(v, got) {
		t.Fatal("canonical roundtrip", e, string(raw))
	}
	if got.AudioPolicy != "preserve" {
		t.Fatal("English label silently became dubbed audio")
	}
	if e := ValidateSeriesMatrixV1([]SeriesVariantSpecV1{v, v}); e == nil {
		t.Fatal("duplicate identities inflated delivery count")
	}
	v.Kind = "cover"
	v.Format = "png"
	if e := v.Validate(); e == nil {
		t.Fatal("static output silently promised audio/duration")
	}
	v.DurationMS = 0
	v.AudioPolicy = "none"
	v.CaptionLanguage = ""
	if e := v.Validate(); e != nil {
		t.Fatal(e)
	}
}
func TestSeriesAdaptationStrictNestedWireAndSourceUnion(t *testing.T) {
	v := seriesVariant()
	raw, _ := json.Marshal(v)
	for _, b := range []string{strings.Replace(string(raw), `"width":1080`, `"width":1080,"width":1920`, 1), strings.Replace(string(raw), `"minFontPixels":32`, `"minFontPixels":32,"autoApprove":true`, 1), strings.Replace(string(raw), `"verifiedAt":""`, `"verifiedAt":null`, 1)} {
		var got SeriesVariantSpecV1
		if e := json.Unmarshal([]byte(b), &got); e == nil {
			t.Fatal("unsafe nested wire", b)
		}
	}
	source := SeriesMasterSelectionV1{Kind: "program", Program: &SeriesProgramSelectionV1{seriesTestA, ScriptHash("fixed plan"), SeriesTimeRangeV1{0, 30000, 1000}}}
	b, _ := json.Marshal(source)
	var got SeriesMasterSelectionV1
	if e := json.Unmarshal(b, &got); e != nil {
		t.Fatal(e)
	}
	bad := strings.Replace(string(b), `"timebase":1000`, `"timebase":1000,"ignoredTake":"another"`, 1)
	if e := json.Unmarshal([]byte(bad), &got); e == nil {
		t.Fatal("nested source range extension")
	}
	source.Design = &SeriesDesignSelectionV1{seriesTestB, 1, ScriptHash("design")}
	if e := source.Validate(); e == nil {
		t.Fatal("mixed fixed master kinds")
	}
}
func TestSeriesAdaptationHumanStagesCannotBeSkipped(t *testing.T) {
	v := SeriesAdaptationExecutionV1{1, "series-adaptation", SeriesAdaptationProfileV1, ScriptHash("package"), 24, 500000, "multiversion-editable-package", SeriesAdaptationStagesV1()}
	if e := v.Validate(); e != nil {
		t.Fatal(e)
	}
	v.Stages[3].RequiresReview = false
	if e := v.Validate(); e == nil {
		t.Fatal("sample human gate disappeared")
	}
	a, b := SeriesAdaptationStagesV1(), SeriesAdaptationStagesV1()
	a[1].DependsOn[0] = "injected"
	if b[1].DependsOn[0] != "source" {
		t.Fatal("mutable shared definition")
	}
}
