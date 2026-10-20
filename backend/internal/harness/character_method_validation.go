package harness

import (
	"orafo/internal/gateway"
	"reflect"
	"strings"
)

var characterMethodCapabilities = []string{"text.generate", "image.generate", "image.reference"}

func validateCharacterDomainMethod(s Skill, caps []gateway.Capability) MethodValidation {
	out := MethodValidation{Valid: true, Checks: []ValidationCheck{}, MissingCapabilities: []string{}, Verification: "deterministic_domain_contract_only"}
	check := func(name string, ok bool, msg string) {
		out.Checks = append(out.Checks, ValidationCheck{name, ok, msg})
		out.Valid = out.Valid && ok
	}
	check("exclusive-domain-execution", s.Execution == nil && s.DomainExecution != nil, "领域方法只能声明一份对应执行合同")
	valid := s.DomainExecution != nil && s.DomainExecution.Kind == "character-package" && s.DomainExecution.Character != nil
	if valid {
		valid = s.DomainExecution.Validate() == nil
	}
	check("six-character-stages", valid, "角色方法需要真实六阶段、固定视图范围、图片尺寸与逐图人工一致性检查")
	check("identity", s.ID != "" && s.Title != "" && semver.MatchString(s.Version), "需要明确名称与固定版本")
	check("applicability", strings.TrimSpace(s.Description) != "" && strings.TrimSpace(s.Instructions) != "" && len(s.WhenNotToUse) > 0, "需说明具体用途与边界")
	check("typed-source-input", len(s.RequiredInputs) == 0 && len(s.Inputs) == 0, "角色描述、可选参考图、身份与预算必须使用明确领域合同")
	check("bounded-domain-actions", len(s.Tools) == 0 && len(s.Steps) == 0, "只能执行角色方法实际受审动作，不能退回任意通用工具")
	check("character-output-contract", reflect.DeepEqual(s.Outputs, []string{"confirmed-identity", "selected-direction", "reviewed-character-views", "fixed-character-package"}), "输出需保留身份、固定方向、逐图检查与真实下载包")
	check("character-capabilities", reflect.DeepEqual(s.Capabilities, characterMethodCapabilities), "本方法固定文字、单图和人物身份参考的实际适配器")
	for _, id := range s.Capabilities {
		found := false
		for _, cap := range caps {
			found = found || cap.ID == id && cap.Available
		}
		if !found {
			out.MissingCapabilities = append(out.MissingCapabilities, id)
		}
	}
	return out
}
