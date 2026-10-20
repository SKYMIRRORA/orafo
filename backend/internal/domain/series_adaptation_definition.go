package domain

import (
	"strings"
	"unicode/utf8"
)

const SeriesAdaptationProfileV1 = "series-adaptation-v1"
const SeriesAdaptationMaxVariantsV1 = 24
const SeriesAdaptationMaxMillisecondsV1 int64 = 500000

// This definition describes a real domain adapter. It is not registered until
// that adapter, its original receipts, and actual render path are installed.
type SeriesAdaptationExecutionV1 struct {
	SchemaVersion         int                       `json:"schemaVersion"`
	Kind                  string                    `json:"kind"`
	Adapter               string                    `json:"adapter"`
	PackageSHA256         string                    `json:"packageSHA256"`
	MaxVariants           int                       `json:"maxVariants"`
	MaxSourceMilliseconds int64                     `json:"maxSourceMilliseconds"`
	OutputKind            string                    `json:"outputKind"`
	Stages                []SeriesAdaptationStageV1 `json:"stages"`
}
type SeriesAdaptationStageV1 struct {
	ID             string   `json:"id"`
	Title          string   `json:"title"`
	Output         string   `json:"output"`
	DependsOn      []string `json:"dependsOn"`
	RequiresReview bool     `json:"requiresReview"`
}

var seriesAdaptationStagesV1 = []struct{ id, title, output string }{
	{"source", "固定主作品", "frozen-master"},
	{"matrix", "规格矩阵", "confirmed-variant-matrix"},
	{"adaptation", "差异与取舍", "confirmed-adaptation-plans"},
	{"sample", "试样审看", "accepted-actual-samples"},
	{"production", "逐版制作", "adopted-variant-outputs"},
	{"package", "多版交付", "fixed-editable-multiversion-package"},
}

func SeriesAdaptationStagesV1() []SeriesAdaptationStageV1 {
	out := []SeriesAdaptationStageV1{}
	for i, s := range seriesAdaptationStagesV1 {
		deps := []string{}
		if i > 0 {
			deps = append(deps, seriesAdaptationStagesV1[i-1].id)
		}
		out = append(out, SeriesAdaptationStageV1{s.id, s.title, s.output, deps, true})
	}
	return out
}
func (v SeriesAdaptationExecutionV1) Validate() error {
	if v.SchemaVersion != 1 || v.Kind != "series-adaptation" || v.Adapter != SeriesAdaptationProfileV1 || !ValidSHA256(v.PackageSHA256) || v.MaxVariants != SeriesAdaptationMaxVariantsV1 || v.MaxSourceMilliseconds != SeriesAdaptationMaxMillisecondsV1 || v.OutputKind != "multiversion-editable-package" || len(v.Stages) != len(seriesAdaptationStagesV1) {
		return seriesInvalid("系列适配须明确六组人工确认、固定来源上限与可编辑多版包")
	}
	for i, s := range v.Stages {
		expected := seriesAdaptationStagesV1[i]
		if s.ID != expected.id || s.Output != expected.output || !s.RequiresReview || !seriesText(s.Title, 1, 100) || s.DependsOn == nil {
			return seriesInvalid("阶段内容或人工确认设置无效")
		}
		if i == 0 && len(s.DependsOn) != 0 || i > 0 && (len(s.DependsOn) != 1 || s.DependsOn[0] != seriesAdaptationStagesV1[i-1].id) {
			return seriesInvalid("阶段依赖顺序无效")
		}
	}
	return nil
}
func seriesText(s string, min, max int) bool {
	return utf8.ValidString(s) && strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) >= min && utf8.RuneCountInString(s) <= max
}
func seriesInvalid(s string) error { return E("series_adaptation_invalid", s) }
func seriesJSON(raw []byte, out any, required, optional []string) error {
	if len(raw) > 2*1024*1024 {
		return seriesInvalid("适配资料过长，请缩减本次范围")
	}
	if e := DecodeTextRevisionObjectStrict(raw, out, required, optional); e != nil {
		return seriesInvalid("适配资料包含缺失、重复、无效或不支持的字段")
	}
	return nil
}
func (v *SeriesAdaptationExecutionV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesAdaptationExecutionV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"schemaVersion", "kind", "adapter", "packageSHA256", "maxVariants", "maxSourceMilliseconds", "outputKind", "stages"}, nil); e != nil {
		return e
	}
	*v = SeriesAdaptationExecutionV1(p)
	return v.Validate()
}
func (v *SeriesAdaptationStageV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesAdaptationStageV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"id", "title", "output", "dependsOn", "requiresReview"}, nil); e != nil {
		return e
	}
	*v = SeriesAdaptationStageV1(p)
	return nil
}
