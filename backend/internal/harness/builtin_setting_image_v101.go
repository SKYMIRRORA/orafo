package harness

// A new immutable catalog version. Existing installs and admitted invocations
// keep 1.0.0 until the author explicitly chooses a different fixed version.
func builtinSettingImageSampleV101() Skill {
	s := builtinSettingImageSample()
	s.Version = "1.0.1"
	s.Description = "将明确的原始设定整理成约300—500汉字的完整文字候选，经你检查接受后制作一张图像试样。文字阶段最多4096输出token，图像阶段预留1000；总输出预算至少5096。达到上限仍可能失败，不自动重试。"
	s.Execution.Stages[0].Budget.MaxOutputTokens = 4096
	s.Execution.Stages[0].Instructions = "只依据本次原始设定、受众与明确偏好，写出约300—500汉字的精简、完整视觉设定正文，先保证正文有清楚结尾。保留作者给出的主体、场景和硬性要求；资料不足时简短指出，不扩写未提供的事实。直接输出可供人检查的正文，避免冗长前言、过程讲解与重复总结。不要声称已生成图片或已被作者接受。"
	return s
}
