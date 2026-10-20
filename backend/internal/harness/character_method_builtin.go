package harness

import (
	_ "embed"
	"orafo/internal/domain"
)

//go:embed character_method_package_v1.json
var characterMethodPackageV1 []byte

func builtinCharacterPackageV1() Skill {
	return Skill{ID: "orafo.character-package", Version: "1.0.0", Title: "角色资产包", Status: "published", Verification: "adapter_implemented_live_unverified",
		Description:    "从明确角色描述和可选身份参考出发，确认识别特征、选择方向，逐图检查转面、表情与姿态，登记可复用和下载的固定版本包。",
		Instructions:   "先收集完整初始描述、1至3个方向、5至12个固定图槽和明确重做预算。身份三字段必须分别保存并由作者确认；未知保持未知。只使用作者选定方向的实际原图作为后续身份参考。每张候选需人工核对识别特征、体貌、身份说明、方向、视图意图与连续性；数量和HTTP成功不代表一致性。全部逐图检查通过后才登记原件ZIP与清单。外部结果未知只核对原运行，不自动换编号或重做。",
		RequiredInputs: []string{}, Inputs: []Variable{}, Tools: []string{}, Steps: []MethodStep{}, Outputs: []string{"confirmed-identity", "selected-direction", "reviewed-character-views", "fixed-character-package"}, Capabilities: append([]string{}, characterMethodCapabilities...),
		WhenNotToUse: []string{"要求模型自动保证角色一致性而不逐图人工检查", "需要确定性保留商品或原图像素的局部修图", "需要动画、配音或多镜头成片"}, Checks: []string{"original_image_bytes", "fixed_baseline_reference", "per_image_human_checks", "fixed_original_zip"},
		DomainExecution: &domain.MethodDomainExecutionV1{SchemaVersion: 1, Kind: "character-package", Character: &domain.CharacterMethodExecutionV1{SchemaVersion: 1, Kind: "character-package", Adapter: domain.CharacterMethodProfileV1, PackageSHA256: domain.ScriptHash(string(characterMethodPackageV1)), MaxDirections: 3, MinViews: 5, MaxViews: 12, ImageSize: "1024x1024", Stages: domain.CharacterMethodStageDefinitionsV1()}}}
}
