package domain

import (
	"strings"
	"unicode/utf8"
)

// Narration is an audio/subtitle domain method. It never declares a video
// result or falls back to the scalar text/image invocation protocol.
type NarrationMethodExecutionV1 struct {
	SchemaVersion         int                                `json:"schemaVersion"`
	Kind                  string                             `json:"kind"`
	Adapter               string                             `json:"adapter"`
	PackageSHA256         string                             `json:"packageSHA256"`
	MaxSentences          int                                `json:"maxSentences"`
	MaxSourceMilliseconds int64                              `json:"maxSourceMilliseconds"`
	OutputKind            string                             `json:"outputKind"`
	Stages                []NarrationMethodStageDefinitionV1 `json:"stages"`
}
type NarrationMethodStageDefinitionV1 struct {
	ID             string   `json:"id"`
	Title          string   `json:"title"`
	Output         string   `json:"output"`
	DependsOn      []string `json:"dependsOn"`
	RequiresReview bool     `json:"requiresReview"`
}

var narrationMethodStages = []struct{ id, title, output string }{
	{"source", "原文与说话人", "confirmed-source-sentences"},
	{"reading", "读音与声音", "confirmed-reading-and-voices"},
	{"audition", "逐句试听", "selected-sentence-audio"},
	{"alignment-mix", "字幕与混音", "confirmed-alignment-and-mix"},
	{"package", "固定结果包", "fixed-audio-subtitle-package"},
}

func NarrationMethodStageDefinitionsV1() []NarrationMethodStageDefinitionV1 {
	out := []NarrationMethodStageDefinitionV1{}
	for i, s := range narrationMethodStages {
		deps := []string{}
		if i > 0 {
			deps = append(deps, narrationMethodStages[i-1].id)
		}
		out = append(out, NarrationMethodStageDefinitionV1{s.id, s.title, s.output, deps, true})
	}
	return out
}
func (v NarrationMethodExecutionV1) Validate() error {
	if v.SchemaVersion != 1 || v.Kind != "narration-caption" || v.Adapter != "narration-caption-v1" || !ValidSHA256(v.PackageSHA256) || v.MaxSentences != 120 || v.MaxSourceMilliseconds != 500000 || v.OutputKind != "audio-subtitle" || len(v.Stages) != len(narrationMethodStages) {
		return E("narration_method_invalid", "旁白与字幕方法须明确五组人审结果、来源上限及音频字幕输出")
	}
	for i, s := range v.Stages {
		if s.ID != narrationMethodStages[i].id || s.Output != narrationMethodStages[i].output || !s.RequiresReview || !utf8.ValidString(s.Title) || strings.TrimSpace(s.Title) == "" || utf8.RuneCountInString(s.Title) > 100 {
			return E("narration_method_invalid", "旁白与字幕阶段结果或人工确认设置无效")
		}
		if i == 0 && len(s.DependsOn) != 0 || i > 0 && (len(s.DependsOn) != 1 || s.DependsOn[0] != narrationMethodStages[i-1].id) {
			return E("narration_method_invalid", "旁白与字幕阶段依赖顺序无效")
		}
	}
	return nil
}
func (v *NarrationMethodExecutionV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationMethodExecutionV1
	var p plain
	if e := narrationMethodJSON(raw, &p, []string{"schemaVersion", "kind", "adapter", "packageSHA256", "maxSentences", "maxSourceMilliseconds", "outputKind", "stages"}, nil); e != nil {
		return e
	}
	*v = NarrationMethodExecutionV1(p)
	return v.Validate()
}

func (v *NarrationMethodStageDefinitionV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationMethodStageDefinitionV1
	var p plain
	if e := narrationMethodJSON(raw, &p, []string{"id", "title", "output", "dependsOn", "requiresReview"}, nil); e != nil {
		return e
	}
	*v = NarrationMethodStageDefinitionV1(p)
	return nil
}
func narrationMethodJSON(raw []byte, out any, required, optional []string) error {
	if len(raw) > 1792*1024 {
		return E("narration_method_invalid", "旁白与字幕资料过大")
	}
	if e := DecodeTextRevisionObjectStrict(raw, out, required, optional); e != nil {
		return E("narration_method_invalid", "旁白与字幕资料包含缺失、重复、无效或不支持的字段")
	}
	return nil
}
