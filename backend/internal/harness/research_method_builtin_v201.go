package harness

import (
	_ "embed"
	"orafo/internal/domain"
)

//go:embed research_method_package_v201.json
var researchMethodPackageV201 []byte

func builtinResearchMethodV201() Skill {
	v := builtinResearchMethodV2()
	v.Version = "2.0.1"
	v.Description += " 新版明确本节候选段落坐标与原稿转译映射；仍需作者逐项核对。"
	v.DomainExecution.Research.PackageSHA256 = domain.ScriptHash(string(researchMethodPackageV201))
	return v
}
