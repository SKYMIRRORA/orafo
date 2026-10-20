package domain

import "strings"

// DomainExecution is separate from G01's scalar-to-candidate stages. A domain
// stage completes only after its original domain facts and human review pass.
// The old Film source and operation envelopes do not gain this new profile.
type StoryMethodExecutionV1 struct {
	SchemaVersion int                            `json:"schemaVersion"`
	Kind          string                         `json:"kind"`
	Adapter       string                         `json:"adapter"`
	PackageSHA256 string                         `json:"packageSHA256"`
	MaxShots      int                            `json:"maxShots"`
	Stages        []StoryMethodStageDefinitionV1 `json:"stages"`
	ImageContext  string                         `json:"imageContext,omitempty"`
	IdeaContext   string                         `json:"ideaContext,omitempty"`
}

type StoryMethodStageDefinitionV1 struct {
	ID             string   `json:"id"`
	Title          string   `json:"title"`
	Output         string   `json:"output"`
	DependsOn      []string `json:"dependsOn"`
	RequiresReview bool     `json:"requiresReview"`
}

var storyMethodStages = []struct{ id, title, output string }{
	{"structure", "结构与时长", "script-revision"},
	{"direction", "角色与场景定向", "direction-set"},
	{"sample", "首个试样", "shot-coverage-set"},
	{"coverage", "覆盖分镜", "shot-coverage-set"},
	{"sound-edit", "声音与剪辑", "timeline-revision"},
	{"package", "固定结果包", "fixed-delivery"},
}

func StoryMethodStageDefinitionsV1() []StoryMethodStageDefinitionV1 {
	out := make([]StoryMethodStageDefinitionV1, 0, len(storyMethodStages))
	for i, s := range storyMethodStages {
		deps := []string{}
		if i > 0 {
			deps = append(deps, storyMethodStages[i-1].id)
		}
		out = append(out, StoryMethodStageDefinitionV1{s.id, s.title, s.output, deps, true})
	}
	return out
}

func (s StoryMethodExecutionV1) Validate() error {
	if e := ValidateStoryIdeaContext(s.IdeaContext); e != nil {
		return e
	}
	if e := ValidateStoryImageContext(s.ImageContext); e != nil {
		return e
	}
	if s.SchemaVersion != 1 || s.Kind != "story-short" || s.Adapter != "story-short-v1" || !ValidSHA256(s.PackageSHA256) || s.MaxShots != 36 || len(s.Stages) != len(storyMethodStages) {
		return E("story_method_invalid", "故事方法执行合同不完整")
	}
	for i, stage := range s.Stages {
		if stage.ID != storyMethodStages[i].id || stage.Output != storyMethodStages[i].output || strings.TrimSpace(stage.Title) == "" || len([]rune(stage.Title)) > 100 || !stage.RequiresReview {
			return E("story_method_invalid", "故事方法必须保留六组结果与逐组人工确认")
		}
		if (i == 0 && len(stage.DependsOn) != 0) || (i > 0 && (len(stage.DependsOn) != 1 || stage.DependsOn[0] != storyMethodStages[i-1].id)) {
			return E("story_method_invalid", "故事阶段的依赖顺序不正确")
		}
	}
	return nil
}
