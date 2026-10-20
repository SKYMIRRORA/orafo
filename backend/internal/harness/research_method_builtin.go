package harness

import (
	_ "embed"
	"orafo/internal/domain"
)

//go:embed research_method_package_v2.json
var researchMethodPackageV2 []byte

// A new explicit version. Neither the old draft method nor an existing install
// gains this domain workflow by discovering the catalogue entry.
func builtinResearchMethodV2() Skill {
	return Skill{ID: "orafo.research-draft", Version: "2.0.0", Title: "资料型长文与脚本", Status: "published", Verification: "adapter_implemented_live_unverified",
		Description:    "固定实际资料摘录，逐项核对论断和冲突，审阅大纲与原稿，按需转为口播或镜头稿，保存可下载的固定文稿与证据包。",
		Instructions:   "先明确目标、受众、语言、篇幅方向、资料选区和全部预算。无资料需作者明确声明；资料原文与选区不可混淆，模型只接收明确选中的材料。论断区分事实、推断与观点，原文支持不等于独立事实核真；冲突与未知保持可读。模型仅提出候选，由作者核对论断、大纲、逐节原稿及全文。保存文字不代表通过审稿，原稿变更使依赖检查过期。口播和镜头转译各自保存独立原稿、映射并人工核对；实际登记 Shot 需单独预览确认，保留旧对象与编号，不截断已写内容。更新资料、导入原编辑器修订、局部修订和撤销都要明确预览影响。全部所选交付物核对通过后，明确命名和版本，保存真实原稿与证据 ZIP；固定版本不代表公开发布。未知结果只查询原操作，不换编号或自动重发；已收到的保存只能明确继续原完整请求。",
		RequiredInputs: []string{}, Inputs: []Variable{}, Tools: []string{}, Steps: []MethodStep{},
		Outputs: append([]string{}, researchMethodOutputs...), Capabilities: append([]string{}, researchMethodCapabilities...),
		WhenNotToUse:    []string{"需要自动保证事实真实或代替人工审稿", "要求编造来源、引语、数字或消除资料本身的冲突", "需要自动联网搜集未知来源或生成图像、声音与成片"},
		Checks:          []string{"actual_selected_source_bytes", "reviewed_claim_evidence", "reviewed_outline_and_full_text", "fixed_translation_source_mapping", "actual_private_evidence_zip"},
		DomainExecution: &domain.MethodDomainExecutionV1{SchemaVersion: 1, Kind: "research-writing", Research: &domain.ResearchMethodExecutionV1{SchemaVersion: 1, Kind: "research-writing", Adapter: domain.ResearchMethodProfileV1, PackageSHA256: domain.ScriptHash(string(researchMethodPackageV2)), MaxSources: domain.ResearchMethodMaxSourcesV1, MaxSections: 24, Stages: domain.ResearchMethodStagesV1()}},
	}
}
