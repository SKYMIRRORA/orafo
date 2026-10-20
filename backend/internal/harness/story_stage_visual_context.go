package harness

import (
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"strings"
	"unicode/utf8"
)

const storyStageVisualCompiler = "orafo-story-image-v2"

// Stage and typed source roles, not text heuristics, select material. Author
// bytes stay intact; technical IDs only enter SourceMap, never model messages.
func renderStoryStageVisual(run Run, render *PromptRender) error {
	if run.Modality != "image" || run.CharacterMethodMedia != nil || run.StoryMethodMedia == nil {
		return invocationError("METHOD_IMAGE_CONTEXT_INVALID", "图像材料不能混用不同方法或媒体入口")
	}
	if e := validateStoryMethodMediaRun(run); e != nil {
		return e
	}
	s := run.StoryMethodMedia.Source
	if s.ImageContext != domain.StoryStageVisualContextV1 || run.Goal != run.StoryMethodMedia.Request.Generation.Prompt {
		return invocationError("STORY_METHOD_UNVERIFIABLE", "原画面要求与方法材料合同不一致")
	}
	next := PromptRender{Compiler: storyStageVisualCompiler, Messages: []gateway.Message{}, Sources: []SourceMap{}, MemoryIDs: []string{}, Excluded: []string{}}
	add := func(text, source string, revision int64) error {
		if !utf8.ValidString(text) {
			return invocationError("METHOD_IMAGE_CONTEXT_INVALID", "图像原文不是有效UTF-8，未修改原文")
		}
		next.Messages = append(next.Messages, gateway.Message{Role: "user", Content: text})
		next.Sources = append(next.Sources, SourceMap{MessageIndex: len(next.Messages) - 1, Source: source, Revision: revision})
		return nil
	}
	var instructions string
	switch s.Stage {
	case "direction":
		label := map[string]string{"character": "角色", "location": "场景", "prop": "道具"}[s.Target.Type]
		if label == "" || len(s.Blocks) != 0 {
			return invocationError("STORY_METHOD_UNVERIFIABLE", "方向图只接受当前明确主体，不能混入全稿场景")
		}
		instructions = "本图用于当前" + label + "的视觉方向确认。只呈现本次明确目标，遵守作者指定的背景、构图与排除项；不演绎其他剧情，不添加未要求的主体、场景或招牌。"
		next.Excluded = append(next.Excluded, "story-script-blocks:direction")
	case "sample", "coverage":
		if s.Target.Type != "shot" {
			return invocationError("STORY_METHOD_UNVERIFIABLE", "试样或覆盖须属于实际原镜头")
		}
		instructions = "本图用于当前镜头的画面。以下原稿材料提供动作、场景与叙事含义；对白、旁白、字幕及未分类原文均不是自动绘制的字样。只绘制作者明确指定为画内文字的内容，不把声音或交付字幕叠进画面；本次画面要求优先。"
	default:
		return invocationError("STORY_METHOD_UNVERIFIABLE", "当前阶段没有图像材料合同")
	}
	if e := add(instructions, "story-method.image-policy:"+s.ImageContext, 1); e != nil {
		return e
	}
	entity := func(v domain.StoryMethodEntityV1, label string) error {
		for _, f := range []struct{ key, label, text string }{{"title", label + "名称", v.Title}, {"content", label + "描述", v.Content}} {
			if e := add(f.label+"：\n"+f.text, "story-method.entity:"+v.ID+":"+f.key, v.Revision); e != nil {
				return e
			}
		}
		if notes, ok := v.Properties["notes"].(string); ok && notes != "" {
			if e := add(label+"保护项：\n"+notes, "story-method.entity:"+v.ID+":notes", v.Revision); e != nil {
				return e
			}
		}
		return nil
	}
	if e := entity(s.Target, "当前目标"); e != nil {
		return e
	}
	if s.Stage != "direction" {
		for _, subject := range s.Subjects {
			if subject.ID != s.Target.ID {
				if e := entity(subject, "本镜关联主体"); e != nil {
					return e
				}
			}
		}
		for _, block := range s.Blocks {
			label := "未分类原稿，仅作叙事语境，不自动转为画中文字"
			switch block.Kind {
			case "scene":
				label = "本镜场景原文"
			case "action":
				label = "本镜动作原文"
			case "dialogue":
				label = "对白语义参考，不绘为字幕或字样"
			case "character":
				label = "说话者原文，不绘为文字标签"
			case "parenthetical":
				label = "表演说明原文"
			case "transition":
				label = "转场语境原文，不绘为文字"
			case "raw":
			default:
				return invocationError("STORY_METHOD_UNVERIFIABLE", "原稿块的真实类型无法核对")
			}
			if e := add(label+"：\n"+block.Text, "story-method.block:"+block.ID+":"+block.Kind, block.ContentRevision); e != nil {
				return e
			}
		}
	}
	// Current explicit author instructions remain one exact message and take the
	// final position. No substring is deleted from English, UUIDs or exclusions.
	if strings.TrimSpace(run.Goal) == "" {
		return invocationError("STORY_METHOD_UNVERIFIABLE", "本次画面要求为空")
	}
	if e := add(run.Goal, "run.goal", 1); e != nil {
		return e
	}
	next.EstimatedTokens = (utf8.RuneCount(marshal(next.Messages)) + 2) / 3
	if next.EstimatedTokens > 24000 {
		return invocationError("CONTEXT_TOO_LARGE", "原图像材料过长，请明确缩小范围；未截断内容")
	}
	RefreshRenderHash(&next)
	*render = next
	return nil
}
