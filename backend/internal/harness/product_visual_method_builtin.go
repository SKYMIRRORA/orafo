package harness

import "orafo/internal/domain"

// This definition is installed explicitly. A published catalogue entry does not
// grant generation authority or assert that this host has the fixed renderer.
func builtinProductVisualV1() Skill {
	return Skill{ID: "orafo.product-visual", Version: "1.0.0", Title: "商品视觉包", Status: "published", Verification: "adapter_implemented_live_unverified",
		Description:    "保留完整商品原图，单独制作背景，保存可编辑构图，逐尺寸人工检查后登记真实 PNG 与源工程 ZIP。",
		Instructions:   "先固定商品原图、逐条确认的资料、可选品牌版本、明确文案与背景方向。未知事实保持未知；商品原图与文案不发送给图像服务。只生成作者明确的背景与光线。使用固定画板环境组合原件、背景和可编辑文字，不把透明度或手工边界确认当作抠图质量证明。每个尺寸必须核对商品、包装文字、文案、品牌、构图和保护项。通过人工检查后才登记实际 PNG 和固定投影的 ORAFO 源工程 ZIP；历史包不代表当前项目头。结果未知只查原操作，同原 ID 的继续操作必须由作者明确发起。",
		RequiredInputs: []string{}, Inputs: []Variable{}, Tools: []string{}, Steps: []MethodStep{},
		Outputs: []string{"selected-background", "editable-designs", "reviewed-pngs", "source-project-zip"}, Capabilities: append([]string{}, productVisualMethodCapabilities...),
		WhenNotToUse:    []string{"没有可核对的商品原图或明确确认的资料", "要求生成的包装文字充当商品事实", "要求模型自动保证像素保护、抠图或人工检查结论", "需要任意字体、外部 URL、PSD 或 AI 工程文件"},
		Checks:          []string{"actual_original_bytes", "fixed_renderer_profile", "human_review_per_output", "actual_png_and_source_zip"},
		DomainExecution: &domain.MethodDomainExecutionV1{SchemaVersion: 1, Kind: "product-visual", ProductVisual: &domain.ProductVisualExecutionV1{SchemaVersion: 1, Kind: "product-visual", Adapter: domain.ProductVisualMethodProfileV1, Compiler: domain.ProductVisualCompilerV1, MaxDirections: 4, MaxRedoImages: 4, ImageSize: "1024x1024", OutputSizes: []string{"square", "portrait", "landscape"}, RendererProfileDigest: "1dff2502592694e44cb55b00792515686942403363f2684a54a2fa685f14fd02"}}}
}
