package harness

import (
	"orafo/internal/gateway"
	"reflect"
	"strings"
)

var narrationMethodCapabilities = []string{"audio.tts", "audio.asr"}
var narrationMethodOutputs = []string{"reviewed-source-sentences", "selected-sentence-audio", "reviewed-subtitle-alignment", "fixed-audio-subtitle-package"}

func validateNarrationDomainMethod(s Skill, caps []gateway.Capability) MethodValidation {
	out := MethodValidation{Valid: true, Checks: []ValidationCheck{}, MissingCapabilities: []string{}, Verification: "deterministic_domain_contract_only"}
	check := func(name string, ok bool, message string) {
		out.Checks = append(out.Checks, ValidationCheck{name, ok, message})
		out.Valid = out.Valid && ok
	}
	valid := s.DomainExecution != nil && s.DomainExecution.Kind == "narration-caption" && s.DomainExecution.Narration != nil
	if valid {
		valid = s.DomainExecution.Validate() == nil
	}
	check("five-audio-human-groups", valid && s.Execution == nil, "五组声音与字幕结果都须经明确人工确认，不承诺成片视频")
	check("identity", s.ID != "" && strings.TrimSpace(s.Title) != "" && semver.MatchString(s.Version), "方法须有固定名称与版本")
	check("applicability", strings.TrimSpace(s.Description) != "" && strings.TrimSpace(s.Instructions) != "" && len(s.WhenNotToUse) > 0, "需说明双源、局部修改与未知恢复的实际边界")
	check("typed-narration-input", len(s.RequiredInputs) == 0 && len(s.Inputs) == 0 && len(s.Tools) == 0 && len(s.Steps) == 0, "只使用明确双源、声音、字幕与预算合同，不开放任意工具或普通文字生成")
	check("audio-subtitle-output", reflect.DeepEqual(s.Outputs, narrationMethodOutputs), "输出原文、明确采用声音、经人审字幕与实际音频字幕包")
	check("real-voice-asr-adapters", reflect.DeepEqual(s.Capabilities, narrationMethodCapabilities), "固定原配音和转录服务；本地混音另核实际工具")
	for _, id := range s.Capabilities {
		found := false
		for _, c := range caps {
			if c.ID == id && c.Available {
				found = true
			}
		}
		if !found {
			out.MissingCapabilities = append(out.MissingCapabilities, id)
		}
	}
	return out
}
