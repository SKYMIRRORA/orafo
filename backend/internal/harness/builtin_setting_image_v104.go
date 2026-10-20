package harness

// The material boundary is versioned. Old installations and admitted attempts
// keep their original definition, prompt and provider request.
func builtinSettingImageSampleV104() Skill {
	s := builtinSettingImageSampleV103()
	s.Version = "1.0.4"
	s.Description = "整理设定并经你确认后，生成一张1536×864像素（16:9）试样。生图仅使用已确认正文与本阶段画面偏好；项目编号、运行规则和文稿整理任务不进入画面提示。仍需逐项审看，不能保证模型完全遵循设定。"
	s.Execution.Stages[1].ImageContext = "accepted-text-v1"
	s.Execution.Stages[1].Instructions = "一幅完整的16:9画面。画面气质：{{tone}}。受众：{{audience}}。细节程度：{{detail}}级。朴素日常感偏好：{{plain}}（true表示保留，false表示不附加这一偏好）。主体、环境、构图、颜色和排除要求遵循以下画面正文，不另加人物、物件或文字。"
	return s
}
