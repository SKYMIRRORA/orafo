package harness

import (
	_ "embed"
	"orafo/internal/domain"
)

//go:embed character_method_package_v101.json
var characterMethodPackageV101 []byte

func builtinCharacterPackageV101() Skill {
	s := builtinCharacterPackageV1()
	s.Version = "1.0.1"
	s.Description = "确认角色身份与方向后，以完整画面材料和固定原图逐图制作、检查并登记角色资产包。"
	s.Instructions += " 图像仅使用已确认身份、作者方向与图槽意图、实际参考图和明确重做说明；系统流程、权限说明与会话记录不进入画面正文。作者原文中的英文、UUID及排除限制完整保留，超出模型长度时明确停止，不截断。"
	s.DomainExecution.Character.ImageContext = domain.FrozenVisualImageContextV1
	s.DomainExecution.Character.PackageSHA256 = domain.ScriptHash(string(characterMethodPackageV101))
	return s
}
