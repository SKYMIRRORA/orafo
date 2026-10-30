package harness

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"regexp"
	"sort"
	"strings"
)

type Variable struct {
	Label    string             `json:"label,omitempty"`
	Default  *Binding           `json:"default,omitempty"`
	Schema   *PromptValueSchema `json:"schema,omitempty"`
	Name     string             `json:"name"`
	Type     string             `json:"type"`
	Required bool               `json:"required"`
	Unit     string             `json:"unit,omitempty"`
	Enum     []string           `json:"enum,omitempty"`
}
type Binding struct {
	Value    any    `json:"value"`
	Source   string `json:"source"`
	Revision int64  `json:"revision"`
	Unit     string `json:"unit,omitempty"`
	Locked   bool   `json:"locked"`
}
type Section struct {
	ID       string `json:"id"`
	Role     string `json:"role"`
	Content  string `json:"content"`
	Revision int64  `json:"revision"`
	Trusted  bool   `json:"trusted"`
	Required bool   `json:"required"`
}
type PromptDefinition struct {
	Modality             string             `json:"modality,omitempty"`
	CapabilityID         string             `json:"capabilityId,omitempty"`
	Parameters           map[string]any     `json:"parameters,omitempty"`
	ID                   string             `json:"id"`
	Version              int64              `json:"version"`
	Title                string             `json:"title"`
	Status               string             `json:"status"`
	Variables            []Variable         `json:"variables"`
	Sections             []Section          `json:"sections"`
	Bindings             map[string]Binding `json:"bindings"`
	RequiredCapabilities []string           `json:"requiredCapabilities"`
	ProtectedFields      map[string]any     `json:"protectedFields,omitempty"`
}
type SourceMap struct {
	MessageIndex int    `json:"messageIndex"`
	Source       string `json:"source"`
	Revision     int64  `json:"revision"`
	Variable     string `json:"variable,omitempty"`
}
type PromptRender struct {
	PersonalProfileRevision int64                     `json:"personalProfileRevision,omitempty"`
	PersonalMemorySources   map[string]int64          `json:"personalMemorySources,omitempty"`
	PersonalSandboxReports  map[string]string         `json:"personalSandboxReports,omitempty"`
	CreativeDecisions       []CreativePinV1           `json:"creativeDecisions,omitempty"`
	ContextSnapshot         *ContextSnapshotPinV1     `json:"contextSnapshot,omitempty"`
	ContextFence            *ContextFenceV1           `json:"contextFence,omitempty"`
	MemoryRetrieval         *MemoryRetrievalPinV1     `json:"memoryRetrieval,omitempty"`
	MemoryHistoryRetrievals []MemoryRetrievalPinV1    `json:"memoryHistoryRetrievals,omitempty"`
	KnowledgeIDs            []string                  `json:"knowledgeIds,omitempty"`
	KnowledgeSelections     []DramaKnowledgeSelection `json:"knowledgeSelections,omitempty"`
	PayloadDeleted          bool                      `json:"payloadDeleted,omitempty"`
	DetailedSources         []PromptSource            `json:"detailedSources,omitempty"`
	BasePreviewID           string                    `json:"basePreviewId,omitempty"`
	Compiler                string                    `json:"compiler"`
	DefinitionID            string                    `json:"definitionId"`
	Version                 int64                     `json:"version"`
	Messages                []gateway.Message         `json:"messages"`
	Sources                 []SourceMap               `json:"sources"`
	Hash                    string                    `json:"hash"`
	EstimatedTokens         int                       `json:"estimatedTokens"`
	MemoryIDs               []string                  `json:"memoryIds"`
	Excluded                []string                  `json:"excluded"`
}

var variablePattern = regexp.MustCompile(`\{\{\s*([a-zA-Z][a-zA-Z0-9_.-]*)\s*\}\}`)

func ValidateBinding(v Variable, b Binding) error {
	invalid := func(msg string) error { return &RuntimeError{Code: "VARIABLE_INVALID", Message: v.Name + ": " + msg} }
	switch v.Type {
	case "text":
		if _, ok := b.Value.(string); !ok {
			return invalid("must be text")
		}
	case "enum":
		s, ok := b.Value.(string)
		if !ok {
			return invalid("must be enum text")
		}
		found := false
		for _, e := range v.Enum {
			if s == e {
				found = true
			}
		}
		if !found {
			return invalid("not an allowed choice")
		}
	case "number-with-unit":
		if _, ok := b.Value.(float64); !ok {
			return invalid("must be numeric")
		}
		if v.Unit == "" || b.Unit != v.Unit {
			return &RuntimeError{"UNIT_MISMATCH", v.Name + " requires " + v.Unit}
		}
	case "boolean":
		if _, ok := b.Value.(bool); !ok {
			return invalid("must be boolean")
		}
	case "list":
		if _, ok := b.Value.([]any); !ok {
			return invalid("must be a list")
		}
	case "object-ref", "asset-ref", "region-ref":
		m, ok := b.Value.(map[string]any)
		if !ok || m["id"] == nil || m["revision"] == nil {
			return invalid("must reference a resource id and revision")
		}
	case "time-range":
		m, ok := b.Value.(map[string]any)
		if !ok {
			return invalid("must contain start, end, unit")
		}
		start, a := m["start"].(float64)
		end, z := m["end"].(float64)
		if !a || !z || start < 0 || end <= start || m["unit"] != "seconds" {
			return invalid("invalid seconds interval")
		}
	case "structured-data":
		if _, ok := b.Value.(map[string]any); !ok {
			return invalid("must be an object")
		}
	default:
		return invalid("unknown variable type")
	}
	return nil
}
func Compile(p PromptDefinition, goal string, memories []MemoryEntry, maxTokens int) (PromptRender, error) {
	r := PromptRender{Compiler: "orafo-prompt-v1", DefinitionID: p.ID, Version: p.Version, Messages: []gateway.Message{}, Sources: []SourceMap{}, MemoryIDs: []string{}, Excluded: []string{}}
	if p.Status == "revoked" {
		return r, &RuntimeError{"VERSION_REVOKED", "Prompt version has been revoked."}
	}
	values := map[string]string{}
	for _, v := range p.Variables {
		b, ok := p.Bindings[v.Name]
		if !ok {
			if v.Required {
				return r, &RuntimeError{"VARIABLE_REQUIRED", v.Name + " is required"}
			}
			continue
		}
		if err := ValidateBinding(v, b); err != nil {
			return r, err
		}
		if locked, ok := p.ProtectedFields[v.Name]; ok {
			a, _ := json.Marshal(locked)
			z, _ := json.Marshal(b.Value)
			if string(a) != string(z) {
				return r, &RuntimeError{"CONTROL_CONFLICT", v.Name + " conflicts with a protected field"}
			}
		}
		if s, ok := b.Value.(string); ok {
			values[v.Name] = s
		} else {
			b, _ := json.Marshal(b.Value)
			values[v.Name] = string(b)
		}
	}
	for _, section := range p.Sections {
		var missing string
		text := variablePattern.ReplaceAllStringFunc(section.Content, func(s string) string {
			name := variablePattern.FindStringSubmatch(s)[1]
			v, ok := values[name]
			if !ok {
				missing = name
			}
			r.Sources = append(r.Sources, SourceMap{len(r.Messages), p.Bindings[name].Source, p.Bindings[name].Revision, name})
			return v
		})
		if missing != "" {
			return r, &RuntimeError{"VARIABLE_REQUIRED", missing + " is not bound"}
		}
		if strings.Contains(text, "{{") || strings.Contains(text, "}}") {
			return r, &RuntimeError{"EXPRESSION_UNSUPPORTED", "Only named variable substitution is allowed; executable expressions are forbidden."}
		}
		role := section.Role
		if role != "system" && role != "user" && role != "assistant" {
			return r, &RuntimeError{"ROLE_INVALID", "Invalid section role"}
		}
		if role == "system" && !section.Trusted {
			return r, &RuntimeError{"UNTRUSTED_INSTRUCTION", "Imported material cannot become a system instruction"}
		}
		r.Sources = append(r.Sources, SourceMap{len(r.Messages), section.ID, section.Revision, ""})
		r.Messages = append(r.Messages, gateway.Message{Role: role, Content: text})
	}
	r.Messages = append(r.Messages, gateway.Message{Role: "user", Content: goal})
	r.Sources = append(r.Sources, SourceMap{len(r.Messages) - 1, "run.goal", 1, ""})
	// Memory is explicitly framed as scoped material, never as system permissions.
	for _, m := range memories {
		if m.Status != "confirmed" {
			r.Excluded = append(r.Excluded, m.ID+":not_confirmed")
			continue
		}
		r.Messages = append(r.Messages, gateway.Message{Role: "user", Content: memoryPromptText(m)})
		r.MemoryIDs = append(r.MemoryIDs, m.ID)
		r.Sources = append(r.Sources, SourceMap{len(r.Messages) - 1, "memory:" + m.ID, m.Revision, ""})
	}
	raw, _ := json.Marshal(r.Messages)
	r.EstimatedTokens = (len([]rune(string(raw))) + 2) / 3
	if r.EstimatedTokens > maxTokens {
		return r, &RuntimeError{"CONTEXT_TOO_LARGE", "Required context does not fit; reduce inputs or split the task. No constraints were truncated."}
	}
	sum := sha256.Sum256(raw)
	r.Hash = hex.EncodeToString(sum[:])
	return r, nil
}
func RefreshRenderHash(r *PromptRender) {
	r.Hash = ""
	raw, _ := json.Marshal(r)
	sum := sha256.Sum256(raw)
	r.Hash = hex.EncodeToString(sum[:])
}

type Skill struct {
	LearningEvidenceRef *MethodLearningEvidenceRef      `json:"learningEvidenceRef,omitempty"`
	DomainExecution     *domain.MethodDomainExecutionV1 `json:"domainExecution,omitempty"`
	Execution           *MethodExecutionV1              `json:"execution,omitempty"`
	ID                  string                          `json:"id"`
	Version             string                          `json:"version"`
	Title               string                          `json:"title"`
	Description         string                          `json:"description"`
	Instructions        string                          `json:"instructions"`
	RequiredInputs      []string                        `json:"requiredInputs"`
	Outputs             []string                        `json:"outputs"`
	Capabilities        []string                        `json:"capabilities"`
	Tools               []string                        `json:"tools"`
	Status              string                          `json:"status"`
	Verification        string                          `json:"verification"`
	WhenNotToUse        []string                        `json:"whenNotToUse"`
	Checks              []string                        `json:"checks"`
	Inputs              []Variable                      `json:"inputs,omitempty"`
	Steps               []MethodStep                    `json:"steps,omitempty"`
	Examples            []MethodExample                 `json:"examples,omitempty"`
}

func BuiltinSkills() []Skill {
	skills := []Skill{
		{ID: "orafo.research-draft", Version: "1.0.0", Title: "资料整理与文稿草稿", Description: "根据明确提供的资料形成可检查的稿件候选", Instructions: "核对目标、受众与资料。区分原文事实和推断；资料不足标为待核验。先形成结构再写稿，检查每个必需观点。只交付候选，不声称审核或发布。", RequiredInputs: []string{"goal"}, Outputs: []string{"draft_text"}, Capabilities: []string{"text.generate"}, Tools: []string{"memory.search", "skill.load"}, Status: "published", Verification: "adapter_implemented_live_unverified", WhenNotToUse: []string{"要求在没有资料时编造精确引语或数据"}, Checks: []string{"nonempty_output", "candidate_registered"}},
		{ID: "orafo.image-candidate", Version: "1.0.0", Title: "单张视觉候选", Description: "从明确方向制作一张独立图片候选", Instructions: "确认用途与构图，生成单张候选并验证图片可解码。候选需要人工比较；不声称身份、文字或商品像素被精确保留。", RequiredInputs: []string{"goal"}, Outputs: []string{"image_asset", "candidate_take"}, Capabilities: []string{"image.generate"}, Tools: []string{}, Status: "published", Verification: "adapter_implemented_live_unverified", WhenNotToUse: []string{"需要蒙版局部修改", "要求确定性保留商品或原图像素"}, Checks: []string{"image_decode", "candidate_registered"}},
		// Published versions remain immutable. This revision must be explicitly
		// selected; adding it never rewrites an existing installation or Run.
		{ID: "orafo.research-draft", Version: "1.0.1", Title: "资料整理与文稿草稿", Description: "按本次目标明确的数量、篇幅与格式交付正文候选", Instructions: "先在内部核对这次的目标、已给事实和必要资料，再组织稿件。最终只交付这次目标要求的正文，严格遵守其数量、字数、语言和格式；要求一条时只给一条，不默认提供多个备选。未明确要求时，不添加标题、编号、解释、制作步骤、待核验清单或建议。空白的通用简报字段不自动成为这次目标的必需输入；给定事实足以完成目标时直接写作。确实缺少完成目标必需的事实时，简短说明缺少什么，不编造引语、数字或来源。区分事实与推断，未经支持的推断不冒充事实。结果是待检查的候选，不声称已被采用、审核或发布。", RequiredInputs: []string{"goal"}, Outputs: []string{"draft_text"}, Capabilities: []string{"text.generate"}, Tools: []string{"memory.search", "skill.load"}, Status: "published", Verification: "adapter_implemented_live_unverified", WhenNotToUse: []string{"要求在没有资料时编造精确引语或数据"}, Checks: []string{"nonempty_output", "candidate_registered"}},
	}
	for i := range skills {
		skills[i].Steps = []MethodStep{{ID: "compile", Kind: "prompt.compile", Title: "核对输入并编译制作条件", Required: true, DependsOn: []string{}}, {ID: "generate", Kind: "model.generate", Title: "按预算制作一个候选", Required: true, DependsOn: []string{"compile"}}, {ID: "validate", Kind: "output.validate", Title: "检查文件并登记候选", Required: true, DependsOn: []string{"generate"}}}
		skills[i].Examples = []MethodExample{{Name: "正常输入", Goal: "制作一个可检查的候选", Bindings: map[string]Binding{}, ExpectValid: true}, {Name: "缺少目标", Goal: "", Bindings: map[string]Binding{}, ExpectValid: false}}
	}
	return append(skills, builtinSettingImageSample(), builtinSettingImageSampleV101(), builtinSettingImageSampleV102(), builtinSettingImageSampleV103(), builtinSettingImageSampleV104(), builtinCharacterPackageV1(), builtinCharacterPackageV101(), builtinStoryShortV020(), builtinStoryShortV021(), builtinStoryShortV022(), builtinStoryShortV023(), builtinStoryShortV024(), builtinStoryShortV025(), builtinProductVisualV1(), builtinNarrationCaptionV1(), ReferenceVideoMethodDefinitionV1(), builtinResearchMethodV2(), builtinResearchMethodV201(), builtinComicStructureV1(), builtinSeriesAdaptationV1(), builtinInterviewProgramV1(), builtinLongVideoStructureV1())
}
func ResolveSkill(ref string) (Skill, error) {
	for _, s := range BuiltinSkills() {
		if ref == s.ID+"@"+s.Version {
			return s, nil
		}
	}
	return Skill{}, &RuntimeError{"SKILL_VERSION_MISSING", "Choose an available pinned skill version."}
}
func SkillNames() []string {
	names := []string{}
	for _, s := range BuiltinSkills() {
		names = append(names, fmt.Sprintf("%s@%s", s.ID, s.Version))
	}
	sort.Strings(names)
	return names
}
