package harness

import (
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"strings"
	"unicode/utf8"
)

const storyVisualCompilerV3 = "orafo-story-image-v3"

// This version changes source selection, never existing author bytes or older
// accepted Runs. Free descriptions remain in the frozen source, not the prompt.
func renderStoryVisualV3(run Run, render *PromptRender) error {
	if run.Modality != "image" || run.CharacterMethodMedia != nil || run.StoryMethodMedia == nil {
		return invocationError("METHOD_IMAGE_CONTEXT_INVALID", "画面材料不属于本次镜头方法")
	}
	if e := validateStoryMethodMediaRun(run); e != nil {
		return e
	}
	s := run.StoryMethodMedia.Source
	if s.ImageContext != domain.StoryStageVisualContextV2 || run.Goal != run.StoryMethodMedia.Request.Generation.Prompt || strings.TrimSpace(run.Goal) == "" {
		return invocationError("STORY_METHOD_UNVERIFIABLE", "本次明确画面要求与固定材料合同不一致")
	}
	return compileStoryVisualV3(s, run.Goal, render)
}

func compileStoryVisualV3(s domain.StoryMethodMediaSourceV1, goal string, render *PromptRender) error {
	next := PromptRender{Compiler: storyVisualCompilerV3, Messages: []gateway.Message{}, Sources: []SourceMap{}, MemoryIDs: []string{}, Excluded: []string{}}
	add := func(text, source string, revision int64) error {
		if !utf8.ValidString(text) {
			return invocationError("METHOD_IMAGE_CONTEXT_INVALID", "画面原文不是有效UTF-8，未修改原文")
		}
		next.Messages = append(next.Messages, gateway.Message{Role: "user", Content: text})
		next.Sources = append(next.Sources, SourceMap{MessageIndex: len(next.Messages) - 1, Source: source, Revision: revision})
		return nil
	}
	// These fields may contain dialogue, delivery captions or prior sheet labels.
	// Neither titles nor free subject descriptions are claimed as visual facts.
	for _, entity := range append([]domain.StoryMethodEntityV1{s.Target}, s.Subjects...) {
		for _, field := range []string{"title", "content", "notes"} {
			next.Excluded = append(next.Excluded, "story-method.entity:"+entity.ID+":"+field)
		}
	}
	switch s.Stage {
	case "direction":
		if (s.Target.Type != "character" && s.Target.Type != "location" && s.Target.Type != "prop") || len(s.Blocks) != 0 {
			return invocationError("STORY_METHOD_UNVERIFIABLE", "方向图只能使用当前明确主体与本次画面要求")
		}
		next.Excluded = append(next.Excluded, "story-script-blocks:direction", "prior-direction-goals")
	case "sample", "coverage":
		if s.Target.Type != "shot" {
			return invocationError("STORY_METHOD_UNVERIFIABLE", "本项不是实际镜头")
		}
		for _, block := range s.Blocks {
			source := "story-method.block:" + block.ID + ":" + block.Kind
			switch block.Kind {
			case "scene", "action", "parenthetical":
				if e := add(block.Text, source, block.ContentRevision); e != nil {
					return e
				}
			case "dialogue", "character", "transition", "raw":
				next.Excluded = append(next.Excluded, source)
			default:
				return invocationError("STORY_METHOD_UNVERIFIABLE", "原稿块类型无法核对")
			}
		}
	default:
		return invocationError("STORY_METHOD_UNVERIFIABLE", "当前阶段没有画面材料合同")
	}
	if e := add(goal, "run.goal", 1); e != nil {
		return e
	}
	next.EstimatedTokens = (utf8.RuneCount(marshal(next.Messages)) + 2) / 3
	if next.EstimatedTokens > 24000 {
		return invocationError("CONTEXT_TOO_LARGE", "原画面材料过长，请明确缩小范围；未截断内容")
	}
	RefreshRenderHash(&next)
	*render = next
	return nil
}
