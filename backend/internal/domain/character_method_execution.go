package domain

import (
	"strings"
	"unicode/utf8"
)

// The character payload is used by the single typed DomainExecution envelope.
// Its presence declares a contract; only the actual runtime registry can make
// that contract runnable.
type CharacterMethodExecutionV1 struct {
	SchemaVersion int                                `json:"schemaVersion"`
	Kind          string                             `json:"kind"`
	Adapter       string                             `json:"adapter"`
	PackageSHA256 string                             `json:"packageSHA256"`
	MaxDirections int                                `json:"maxDirections"`
	MinViews      int                                `json:"minViews"`
	MaxViews      int                                `json:"maxViews"`
	ImageSize     string                             `json:"imageSize"`
	Stages        []CharacterMethodStageDefinitionV1 `json:"stages"`
	ImageContext  string                             `json:"imageContext,omitempty"`
}
type CharacterMethodStageDefinitionV1 struct {
	ID             string   `json:"id"`
	Title          string   `json:"title"`
	Output         string   `json:"output"`
	DependsOn      []string `json:"dependsOn"`
	RequiresReview bool     `json:"requiresReview"`
}

var characterMethodDefinitions = []struct{ id, title, output string }{
	{"identity", "识别特征与身份确认", "confirmed-identity-version"},
	{"direction", "方向候选与基准选择", "fixed-direction-pin"},
	{"view-plan", "转面、表情与姿态计划", "fixed-view-plan"},
	{"images", "逐图候选与局部重做", "view-candidates"},
	{"consistency", "逐图人物一致性检查", "per-image-human-reviews"},
	{"package", "命名、固定版本与可复用包", "fixed-character-package"},
}

func CharacterMethodStageDefinitionsV1() []CharacterMethodStageDefinitionV1 {
	out := []CharacterMethodStageDefinitionV1{}
	for i, v := range characterMethodDefinitions {
		deps := []string{}
		if i > 0 {
			deps = append(deps, characterMethodDefinitions[i-1].id)
		}
		out = append(out, CharacterMethodStageDefinitionV1{v.id, v.title, v.output, deps, true})
	}
	return out
}
func (v CharacterMethodExecutionV1) Validate() error {
	if e := ValidateDomainImageContext(v.ImageContext); e != nil {
		return e
	}
	if v.SchemaVersion != 1 || v.Kind != "character-package" || v.Adapter != "character-package-v1" || !ValidSHA256(v.PackageSHA256) || v.MaxDirections != 3 || v.MinViews != 5 || v.MaxViews != 12 || v.ImageSize != "1024x1024" || len(v.Stages) != len(characterMethodDefinitions) {
		return E("character_method_invalid", "角色资产包执行合同必须明确六阶段、方向与覆盖范围以及实际图片尺寸")
	}
	for i, s := range v.Stages {
		if s.ID != characterMethodDefinitions[i].id || s.Output != characterMethodDefinitions[i].output || !utf8.ValidString(s.Title) || strings.TrimSpace(s.Title) == "" || utf8.RuneCountInString(s.Title) > 100 || !s.RequiresReview {
			return E("character_method_invalid", "角色方法必须保留原六阶段结果与明确人工确认")
		}
		if (i == 0 && len(s.DependsOn) != 0) || (i > 0 && (len(s.DependsOn) != 1 || s.DependsOn[0] != characterMethodDefinitions[i-1].id)) {
			return E("character_method_invalid", "角色阶段依赖必须按原六阶段顺序")
		}
	}
	return nil
}
func (v *CharacterMethodExecutionV1) UnmarshalJSON(raw []byte) error {
	if e := validateDomainImageContextJSON(raw); e != nil {
		return e
	}
	type plain CharacterMethodExecutionV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"schemaVersion", "kind", "adapter", "packageSHA256", "maxDirections", "minViews", "maxViews", "imageSize", "stages"}); e != nil {
		return e
	}
	*v = CharacterMethodExecutionV1(p)
	return v.Validate()
}
