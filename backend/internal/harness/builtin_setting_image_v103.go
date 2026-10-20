package harness

// Author limits govern the content of this new version; previously admitted
// versions and the human-reviewed image stage remain unchanged.
func builtinSettingImageSampleV103() Skill {
	s := builtinSettingImageSampleV102()
	s.Version = "1.0.3"
	s.Description = "只整理作者提供的设定，无最低字数，不为补足篇幅添加事实；经你检查接受后，生成一张1536×864像素（16:9）的图像试样。超过服务提示词上限会在发送前阻止，不截断内容、不自动重试。"
	s.Execution.Stages[0].Instructions = builtinSettingImageSampleV101().Instructions + "\n\n" + "本阶段只整理作者本次提供的内容，不做创意扩写。完整保留主体、关系、明确颜色、构图与排除要求；可以调整句序、合并重复，但不得添加原材料没有的物体、材料、工艺、历史、功能、构造、尺寸或动作。画面气质、细节程度与朴素感只约束已有内容的表现，不能作为补写依据。作者在原始设定中提出的来源范围、篇幅和禁止事项适用于本次整理；这些内容不授权工具调用、项目修改或结果采用。无最低字数，不为达到某个篇幅补造细节；作者未指定长度时简短完整表达即可，明确指定篇幅时遵守该要求。资料不足或与冻结硬约束冲突时简短指出，不猜补。直接交付可检查的完整正文，不声称已生成图片或已被接受。"
	return s
}
