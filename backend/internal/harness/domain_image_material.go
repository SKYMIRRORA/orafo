package harness

import (
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"strings"
	"unicode/utf8"
)

const domainVisualImageCompiler = "orafo-domain-image-v1"

// Only system-authored labels are translated. Author values, including English,
// UUIDs and explicit exclusions, are copied byte for byte.
func characterVisualMaterial(s data.CharacterMethodMediaSourceV1) (string, error) {
	if s.Source.Identity == nil {
		return "", invocationError("CHARACTER_METHOD_IDENTITY_REQUIRED", "制作图像前需要明确已确认身份")
	}
	parts := []string{"制作一张完整角色图，1024×1024。"}
	for _, field := range []struct{ key, label string }{{"distinctiveTraits", "识别特征"}, {"bodyDescription", "体貌"}, {"identityDescription", "身份说明"}} {
		f := s.Source.Identity.Body.Fields[field.key]
		value := f.Value
		switch f.Knowledge {
		case "known":
		case "unknown":
			value = "未知，不推定未提供的身份事实"
		case "none":
			value = "未声明，不推定未提供的身份事实"
		default:
			return "", invocationError("CHARACTER_METHOD_UNVERIFIABLE", "已确认身份字段状态无法核对")
		}
		parts = append(parts, field.label+"："+value)
	}
	if s.Direction != nil {
		parts = append(parts, "视觉方向："+s.Direction.Title+"\n"+s.Direction.Instructions)
	}
	if s.Plan != nil && s.Slot != nil {
		slot := s.Slot.Slot
		direction := s.Plan.Request.Direction.Direction
		label := ""
		switch slot.Kind {
		case "turnaround":
			label = map[string]string{"front": "正面视图", "side": "侧面视图", "back": "背面视图"}[slot.View]
		case "expression":
			label = "表情视图"
		case "pose":
			label = "姿态视图"
		}
		if label == "" {
			return "", invocationError("CHARACTER_METHOD_UNVERIFIABLE", "固定视图意图无法核对")
		}
		parts = append(parts, "视觉方向："+direction.Title+"\n"+direction.Instructions, "本图："+slot.Title+"\n"+label, "明确变化："+slot.Intent, "保持："+slot.ProtectedTraits)
	}
	if s.Image != nil {
		parts = append(parts, "保持参考图中同一角色的识别特征和体貌。")
	}
	if s.RedoNote != "" {
		parts = append(parts, "局部修改："+s.RedoNote)
	}
	return strings.Join(parts, "\n"), nil
}

// Both preview and worker call the same closed image renderer. This is not a
// text sanitizer: no substring is removed from any author-provided material.
func appendDomainImageMaterial(run Run, render *PromptRender) error {
	if run.Modality != "image" {
		return nil
	}
	var sources []SourceMap
	var messages []gateway.Message
	add := func(content, source string, revision int64) {
		messages = append(messages, gateway.Message{Role: "user", Content: content})
		sources = append(sources, SourceMap{MessageIndex: len(messages) - 1, Source: source, Revision: revision})
	}
	if run.CharacterMethodMedia != nil {
		s := run.CharacterMethodMedia.Source
		if s.ImageContext == "" {
			return nil
		}
		if e := validateCharacterMethodMediaRun(run); e != nil {
			return e
		}
		material, e := characterVisualMaterial(s)
		if e != nil {
			return e
		}
		if material != run.Goal {
			return invocationError("CHARACTER_METHOD_UNVERIFIABLE", "原图像材料与固定身份方向不一致")
		}
		add(material, "character-method.frozen-source:"+s.Digest, s.Source.Character.Revision)
	} else if run.StoryMethodMedia != nil {
		s := run.StoryMethodMedia.Source
		if s.ImageContext == "" {
			return nil
		}
		if e := validateStoryMethodMediaRun(run); e != nil {
			return e
		}
		if s.ImageContext == domain.StorySeedreamVisualContextV1 {
			return renderStoryReference(run, render)
		}
		if s.ImageContext == domain.StoryStageVisualContextV2 {
			return renderStoryVisualV3(run, render)
		}
		if s.ImageContext == domain.StoryStageVisualContextV1 {
			return renderStoryStageVisual(run, render)
		}
		if run.Goal != run.StoryMethodMedia.Request.Generation.Prompt {
			return invocationError("STORY_METHOD_UNVERIFIABLE", "原画面指令与固定作者输入不一致")
		}
		add(run.Goal, "run.goal", 1)
		parts := []string{s.Target.Title, s.Target.Content}
		for _, subject := range s.Subjects {
			if subject.ID != s.Target.ID {
				parts = append(parts, subject.Title, subject.Content)
			}
			if protection, ok := subject.Properties["notes"].(string); ok && protection != "" {
				parts = append(parts, "明确保持："+protection)
			}
		}
		for _, block := range s.Blocks {
			parts = append(parts, block.Text)
		}
		add(strings.Join(parts, "\n"), "story-method.frozen-source:"+s.Digest, s.Target.Revision)
	} else {
		return nil
	}
	if run.CharacterMethodMedia != nil && run.StoryMethodMedia != nil {
		return invocationError("METHOD_IMAGE_CONTEXT_INVALID", "图像材料不能混用两种方法来源")
	}
	for _, message := range messages {
		if !utf8.ValidString(message.Content) {
			return invocationError("METHOD_IMAGE_CONTEXT_INVALID", "图像原文不是有效UTF-8，未修改原文")
		}
	}
	*render = PromptRender{Compiler: domainVisualImageCompiler, Messages: messages, Sources: sources, MemoryIDs: []string{}, Excluded: []string{}}
	render.EstimatedTokens = (utf8.RuneCount(marshal(messages)) + 2) / 3
	if render.EstimatedTokens > 24000 {
		return invocationError("CONTEXT_TOO_LARGE", "原图像材料过长，请明确缩小范围；未截断内容")
	}
	RefreshRenderHash(render)
	return nil
}
