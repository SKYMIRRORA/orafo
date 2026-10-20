package harness

import (
	"io/fs"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/skills"
	"reflect"
	"strings"
)

var seriesAdaptationCapabilities = []string{"text.generate", "audio.tts", "audio.asr"}
var seriesAdaptationOutputs = []string{"frozen-master", "confirmed-adaptation-plans", "accepted-actual-samples", "adopted-variant-outputs", "fixed-editable-multiversion-package"}

func validateSeriesAdaptationMethod(s Skill, caps []gateway.Capability) MethodValidation {
	out := MethodValidation{Valid: true, Checks: []ValidationCheck{}, MissingCapabilities: []string{}, Verification: "deterministic_domain_contract_only"}
	check := func(name string, ok bool, message string) {
		out.Checks = append(out.Checks, ValidationCheck{name, ok, message})
		if !ok {
			out.Valid = false
		}
	}
	check("identity", s.Title != "" && semver.MatchString(s.Version), "明确方法标题与版本")
	check("instructions", strings.TrimSpace(s.Instructions) != "" && s.Description != "" && len(s.WhenNotToUse) > 0, "保存真实适用范围与方法说明")
	check("strict-domain", s.Execution == nil && s.DomainExecution != nil && s.DomainExecution.Kind == "series-adaptation" && s.DomainExecution.SeriesAdaptation != nil && s.DomainExecution.Validate() == nil, "只允许明确系列适配领域执行")
	check("no-generic-fallback", len(s.Inputs) == 0 && len(s.RequiredInputs) == 0 && len(s.Tools) == 0 && len(s.Steps) == 0, "使用完整领域输入，不降级通用文字或模板执行")
	check("complete-outputs", reflect.DeepEqual(s.Outputs, seriesAdaptationOutputs), "交付固定原件、逐版差异、人审输出和可编辑多版包")
	check("declared-capabilities", reflect.DeepEqual(s.Capabilities, seriesAdaptationCapabilities), "明确文本、配音与转录能力；每次使用另核独立额度")
	for _, want := range seriesAdaptationCapabilities {
		found := false
		for _, cap := range caps {
			found = found || (cap.ID == want && cap.Available)
		}
		if !found {
			out.MissingCapabilities = append(out.MissingCapabilities, want)
		}
	}
	return out
}

// Installation exposes the fixed domain executor. Publication is not a claim
// that a provider's translation, voice or timing has passed human review.
func builtinSeriesAdaptationV1() Skill {
	p, e := skills.SeriesAdaptation()
	if e != nil {
		panic(e)
	}
	raw, e := fs.ReadFile(skills.SeriesAdaptationFS(), "SKILL.md")
	if e != nil {
		panic(e)
	}
	return Skill{ID: p.Metadata.ID, Version: p.Metadata.Version, Title: p.Metadata.Title, Description: p.Metadata.Description, Status: "published", Verification: "adapter_implemented_live_unverified", Instructions: string(raw), WhenNotToUse: p.Metadata.WhenNotToUse, Inputs: []Variable{}, RequiredInputs: []string{}, Capabilities: append([]string{}, seriesAdaptationCapabilities...), Tools: []string{}, Steps: []MethodStep{}, Outputs: append([]string{}, seriesAdaptationOutputs...), Checks: []string{"fixed-master-bytes", "content-protection-and-explicit-tradeoffs", "actual-sample-and-human-review", "per-variant-original-recovery", "editable-import-edit-render-roundtrip"}, DomainExecution: &domain.MethodDomainExecutionV1{SchemaVersion: 1, Kind: "series-adaptation", SeriesAdaptation: &p.Definition}}
}
