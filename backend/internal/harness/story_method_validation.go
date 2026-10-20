package harness

import (
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"reflect"
	"strings"
)

var storyMethodCapabilities = []string{"text.generate", "image.generate", "image.reference", "video.first_frame", "audio.tts", "audio.asr"}

func validateStoryDomainMethod(skill Skill, capabilities []gateway.Capability) MethodValidation {
	out := MethodValidation{Valid: true, Checks: []ValidationCheck{}, MissingCapabilities: []string{}, Verification: "deterministic_domain_contract_only"}
	check := func(name string, ok bool, msg string) {
		out.Checks = append(out.Checks, ValidationCheck{name, ok, msg})
		out.Valid = out.Valid && ok
	}
	check("exclusive-domain-execution", skill.Execution == nil && skill.DomainExecution != nil, "故事领域方法不能同时声明单候选执行流程")
	check("identity", skill.Title != "" && skill.ID != "" && semver.MatchString(skill.Version), "需要明确的方法名称和不可变版本")
	check("applicability", strings.TrimSpace(skill.Description) != "" && strings.TrimSpace(skill.Instructions) != "" && len(skill.WhenNotToUse) > 0, "需要说明用途、边界和实际操作")
	valid := skill.DomainExecution != nil && skill.DomainExecution.Kind == "story-short" && skill.DomainExecution.Story != nil
	if valid {
		valid = skill.DomainExecution.Validate() == nil
	}
	check("six-domain-groups", valid, "必须保留六组真实领域结果及人工确认")
	check("typed-domain-input", len(skill.Inputs) == 0 && len(skill.RequiredInputs) == 0, "故事方法使用明确的原话或原稿输入合同，不将领域来源转换成通用文字变量")
	check("domain-output-contract", reflect.DeepEqual(skill.Outputs, []string{"reviewed-script", "reviewed-directions", "reviewed-shot-coverage", "reviewed-timeline", "fixed-delivery-package"}), "结果包须保留可编辑原件、审看记录与固定交付")
	check("bounded-tools", len(skill.Tools) == 0, "领域方法只能通过专用受审动作派发，不能开放任意通用工具")
	expectedCapabilities := storyMethodCapabilities
	if valid && skill.DomainExecution.Story.ImageContext == domain.StorySeedreamVisualContextV1 {
		expectedCapabilities = []string{"text.generate", gateway.SeedreamReferenceCapability, "video.first_frame", "audio.tts", "audio.asr"}
	}
	check("domain-capabilities", reflect.DeepEqual(skill.Capabilities, expectedCapabilities), "本版本需固定文字、身份图像、首帧视频、逐句声音和转录适配器")
	for _, required := range skill.Capabilities {
		available := false
		for _, cap := range capabilities {
			available = available || cap.ID == required && cap.Available
		}
		if !available {
			out.MissingCapabilities = append(out.MissingCapabilities, required)
		}
	}
	return out
}
