package harness

import (
	"orafo/internal/gateway"
	"reflect"
	"strings"
)

var productVisualMethodCapabilities = []string{"image.generate"}

func validateProductVisualDomainMethod(s Skill, caps []gateway.Capability) MethodValidation {
	out := MethodValidation{Valid: true, Checks: []ValidationCheck{}, MissingCapabilities: []string{}, Verification: "deterministic_domain_contract_only"}
	check := func(name string, ok bool, msg string) {
		out.Checks = append(out.Checks, ValidationCheck{name, ok, msg})
		out.Valid = out.Valid && ok
	}
	check("exclusive-domain-execution", s.Execution == nil && s.DomainExecution != nil, "领域方法只能声明一份对应执行合同")
	valid := s.DomainExecution != nil && s.DomainExecution.Kind == "product-visual" && s.DomainExecution.ProductVisual != nil
	if valid {
		valid = s.DomainExecution.Validate() == nil
	}
	check("product-visual-execution", valid, "商品方法需要固定背景范围、三种输出尺寸与精确画板环境")
	check("identity", s.ID != "" && s.Title != "" && semver.MatchString(s.Version), "需要明确名称与固定版本")
	check("applicability", strings.TrimSpace(s.Description) != "" && strings.TrimSpace(s.Instructions) != "" && len(s.WhenNotToUse) > 0, "需说明具体用途与边界")
	check("typed-source-input", len(s.RequiredInputs) == 0 && len(s.Inputs) == 0, "商品、原图、确认资料、背景、图层与预算必须使用明确领域合同")
	check("bounded-domain-actions", len(s.Tools) == 0 && len(s.Steps) == 0, "只能执行商品方法实际受审动作，不能退回任意通用工具")
	check("product-visual-output-contract", reflect.DeepEqual(s.Outputs, []string{"selected-background", "editable-designs", "reviewed-pngs", "source-project-zip"}), "输出需要真实背景、可编辑图层、逐图检查与源工程ZIP")
	check("product-visual-capabilities", reflect.DeepEqual(s.Capabilities, productVisualMethodCapabilities), "本方法只生成背景；商品原件和文案不送入图像服务")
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
