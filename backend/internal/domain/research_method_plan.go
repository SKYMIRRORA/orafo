package domain

import (
	"encoding/json"
	"fmt"
	"reflect"
)

const ResearchMethodProfileV1 = "research-writing-v1"

type ResearchMethodStageV1 struct {
	ID             string   `json:"id"`
	Title          string   `json:"title"`
	Output         string   `json:"output"`
	DependsOn      []string `json:"dependsOn"`
	RequiresReview bool     `json:"requiresReview"`
}

func ResearchMethodStagesV1() []ResearchMethodStageV1 {
	ids := []string{"sources", "claims", "outline", "draft", "check-translate", "package"}
	names := []string{"资料与目标", "摘录与论点", "大纲", "正文", "核对与转译", "固定与交付"}
	outputs := []string{"fixed-sources", "reviewed-claims", "reviewed-outline", "script-revision", "reviewed-deliverables", "fixed-delivery"}
	out := []ResearchMethodStageV1{}
	for i, id := range ids {
		deps := []string{}
		if i > 0 {
			deps = append(deps, ids[i-1])
		}
		out = append(out, ResearchMethodStageV1{id, names[i], outputs[i], deps, true})
	}
	return out
}

type ResearchMethodExecutionV1 struct {
	SchemaVersion int                     `json:"schemaVersion"`
	Kind          string                  `json:"kind"`
	Adapter       string                  `json:"adapter"`
	PackageSHA256 string                  `json:"packageSHA256"`
	MaxSources    int                     `json:"maxSources"`
	MaxSections   int                     `json:"maxSections"`
	Stages        []ResearchMethodStageV1 `json:"stages"`
}

func (v ResearchMethodExecutionV1) Validate() error {
	if v.SchemaVersion != 1 || v.Kind != "research-writing" || v.Adapter != ResearchMethodProfileV1 || !ValidSHA256(v.PackageSHA256) || v.MaxSources != ResearchMethodMaxSourcesV1 || v.MaxSections != 24 || len(v.Stages) != 6 {
		return E("research_method_invalid", "资料写作方法执行合同不完整")
	}
	want := ResearchMethodStagesV1()
	for i, s := range v.Stages {
		if s.ID != want[i].ID || s.Output != want[i].Output || !s.RequiresReview || !reflect.DeepEqual(s.DependsOn, want[i].DependsOn) || !researchText(s.Title, 300, false) {
			return E("research_method_invalid", "资料写作必须保留六组来源、文本和人工确认结果")
		}
	}
	return nil
}

type ResearchMethodBudgetV1 struct {
	MaxProviderOperations int `json:"maxProviderOperations"`
	MaxOutputTokens       int `json:"maxOutputTokens"`
	MaxLocalOperations    int `json:"maxLocalOperations"`
	MaxDurationSeconds    int `json:"maxDurationSeconds"`
	MaxConcurrent         int `json:"maxConcurrent"`
	MaxRedo               int `json:"maxRedo"`
}

func (v ResearchMethodBudgetV1) Validate() error {
	if v.MaxProviderOperations < 0 || v.MaxProviderOperations > 64 || v.MaxOutputTokens < 0 || v.MaxOutputTokens > 1048576 || v.MaxLocalOperations < 1 || v.MaxLocalOperations > 1024 || v.MaxDurationSeconds < 60 || v.MaxDurationSeconds > 86400 || v.MaxConcurrent < 1 || v.MaxConcurrent > 3 || v.MaxRedo < 0 || v.MaxRedo > 12 {
		return E("research_method_budget_invalid", "请明确核对外部请求、总输出、领域操作、时限、并发和重做上限")
	}
	return nil
}

type ResearchMethodModelLimitsV1 struct {
	ClaimsTokens   int `json:"claimsTokens"`
	OutlineTokens  int `json:"outlineTokens"`
	SectionTokens  int `json:"sectionTokens"`
	SpokenTokens   int `json:"spokenTokens"`
	ShotTokens     int `json:"shotTokens"`
	RevisionTokens int `json:"revisionTokens"`
}
type ResearchMethodDeliverablesV1 struct {
	SpokenScript bool `json:"spokenScript"`
	ShotScript   bool `json:"shotScript"`
}
type ResearchMethodInputV1 struct {
	SchemaVersion    int                          `json:"schemaVersion"`
	Topic            string                       `json:"topic"`
	Audience         string                       `json:"audience"`
	Goal             string                       `json:"goal"`
	Language         string                       `json:"language"`
	Constraints      string                       `json:"constraints"`
	ProtectedText    string                       `json:"protectedText"`
	TargetCharacters int                          `json:"targetCharacters"`
	MaxSections      int                          `json:"maxSections"`
	MaxShots         int                          `json:"maxShots"`
	Sources          []ResearchMethodSourceRefV1  `json:"sources"`
	NoSources        bool                         `json:"noSources"`
	Deliverables     ResearchMethodDeliverablesV1 `json:"deliverables"`
	ModelLimits      ResearchMethodModelLimitsV1  `json:"modelLimits"`
	Budget           ResearchMethodBudgetV1       `json:"budget"`
}

func (v ResearchMethodInputV1) Validate() error {
	if (!v.Deliverables.ShotScript && v.MaxShots != 0) || (v.Deliverables.ShotScript && (v.MaxShots < 1 || v.MaxShots > 36)) {
		return E("research_method_input_invalid", "未选择镜头转译时登记镜头上限需为0；选择后请明确1–36个实际Shot的上限，不截断镜头稿")
	}
	if v.SchemaVersion != 1 || !researchText(v.Topic, 1200, false) || !researchText(v.Audience, 1200, false) || !researchText(v.Goal, 8000, false) || !researchText(v.Language, 300, false) || !researchText(v.Constraints, 8000, true) || !researchText(v.ProtectedText, 8000, true) || v.TargetCharacters < 100 || v.TargetCharacters > 30000 || v.MaxSections < 1 || v.MaxSections > 24 || v.Sources == nil || len(v.Sources) > ResearchMethodMaxSourcesV1 || v.NoSources != (len(v.Sources) == 0) {
		return E("research_method_input_invalid", "请明确写作目标、受众、语言、篇幅方向、来源选择与章节上限；无资料需单独声明")
	}
	seen := map[string]bool{}
	for _, s := range v.Sources {
		if e := s.Validate(); e != nil {
			return e
		}
		if seen[s.SourceID] {
			return E("research_source_invalid", "来源身份重复")
		}
		seen[s.SourceID] = true
	}
	if e := v.Budget.Validate(); e != nil {
		return e
	}
	for _, n := range []int{v.ModelLimits.ClaimsTokens, v.ModelLimits.OutlineTokens, v.ModelLimits.SectionTokens} {
		if n != 0 && (n < 1024 || n > 16384) {
			return E("research_method_budget_invalid", "每类候选需明确手工完成（0）或1024–16384输出tokens上限")
		}
	}
	for _, x := range []struct {
		enabled bool
		tokens  int
	}{{v.Deliverables.SpokenScript, v.ModelLimits.SpokenTokens}, {v.Deliverables.ShotScript, v.ModelLimits.ShotTokens}, {v.Budget.MaxRedo > 0, v.ModelLimits.RevisionTokens}} {
		if (!x.enabled && x.tokens != 0) || (x.enabled && x.tokens != 0 && (x.tokens < 1024 || x.tokens > 16384)) {
			return E("research_method_budget_invalid", "未选择的转译和重做不得隐藏分配；已选择的输出需明确手工完成（0）或tokens上限")
		}
	}
	return nil
}

type ResearchMethodPlannedTaskV1 struct {
	Key             string `json:"key"`
	Stage           string `json:"stage"`
	MaxOutputTokens int    `json:"maxOutputTokens"`
	Conditional     bool   `json:"conditional"`
}
type ResearchMethodPlanCostV1 struct {
	ProviderOperations     int `json:"providerOperations"`
	OutputTokens           int `json:"outputTokens"`
	CandidateRegistrations int `json:"candidateRegistrations"`
	HumanActions           int `json:"humanActions"`
	ScriptActions          int `json:"scriptActions"`
	RedoActions            int `json:"redoActions"`
	ShotRequirementActions int `json:"shotRequirementActions"`
	ShotProposalActions    int `json:"shotProposalActions"`
	ShotApplyActions       int `json:"shotApplyActions"`
	ShotReviewActions      int `json:"shotReviewActions"`
	LocalOperations        int `json:"localOperations"`
}
type ResearchMethodInitialPlanV1 struct {
	SchemaVersion      int                              `json:"schemaVersion"`
	Profile            string                           `json:"profile"`
	Input              ResearchMethodInputV1            `json:"input"`
	Sources            []ResearchMethodSourceSnapshotV1 `json:"sources"`
	SourcesDigest      string                           `json:"sourcesDigest"`
	SelectedInputBytes int                              `json:"selectedInputBytes"`
	Tasks              []ResearchMethodPlannedTaskV1    `json:"tasks"`
	Cost               ResearchMethodPlanCostV1         `json:"cost"`
	Digest             string                           `json:"digest"`
}

func CompileResearchMethodInitialPlanV1(v ResearchMethodInputV1, sources []ResearchMethodSourceSnapshotV1) (ResearchMethodInitialPlanV1, error) {
	out := ResearchMethodInitialPlanV1{SchemaVersion: 1, Profile: ResearchMethodProfileV1, Input: v, Sources: sources, SourcesDigest: ResearchMethodSourcesDigestV1(sources), Tasks: []ResearchMethodPlannedTaskV1{}}
	if e := v.Validate(); e != nil {
		return out, e
	}
	if e := ValidateResearchMethodSourcesV1(sources, v.NoSources); e != nil {
		return out, e
	}
	if len(v.Sources) != len(sources) {
		return out, E("research_source_mismatch", "固定资料数量与本次选择不一致")
	}
	for i, s := range sources {
		if !reflect.DeepEqual(v.Sources[i], s.Source) {
			return out, E("research_source_mismatch", "固定资料内容或顺序与本次选择不一致")
		}
		out.SelectedInputBytes += len(s.Text)
	}
	add := func(key, stage string, tokens int, conditional bool) {
		if tokens == 0 {
			return
		}
		out.Tasks = append(out.Tasks, ResearchMethodPlannedTaskV1{key, stage, tokens, conditional})
		out.Cost.ProviderOperations++
		out.Cost.OutputTokens += tokens
	}
	add("claims", "claims", v.ModelLimits.ClaimsTokens, false)
	add("outline", "outline", v.ModelLimits.OutlineTokens, false)
	for i := 0; i < v.MaxSections; i++ {
		add(fmt.Sprintf("section-%02d", i+1), "draft", v.ModelLimits.SectionTokens, true)
	}
	translations := 0
	if v.Deliverables.SpokenScript {
		translations++
		add("spoken-script", "check-translate", v.ModelLimits.SpokenTokens, false)
	}
	if v.Deliverables.ShotScript {
		translations++
		add("shot-script", "check-translate", v.ModelLimits.ShotTokens, false)
	}
	for i := 0; i < v.Budget.MaxRedo; i++ {
		add(fmt.Sprintf("revision-%02d", i+1), "revision", v.ModelLimits.RevisionTokens, true)
	}
	// Reservations describe a complete successful route, not observed use. A
	// candidate registration, each explicit review/commit and each redo consume
	// their original ledger action once. Additional edits require remaining budget.
	out.Cost.CandidateRegistrations = out.Cost.ProviderOperations
	out.Cost.HumanActions = 5 + v.MaxSections + translations  // sources, claims, outline, final coverage, package; per-text review
	out.Cost.ScriptActions = 1 + v.MaxSections + translations // original article initialize, section apply, optional script apply
	out.Cost.RedoActions = v.Budget.MaxRedo
	out.Cost.ShotRequirementActions = v.MaxShots
	out.Cost.ShotProposalActions = v.MaxShots
	out.Cost.ShotApplyActions = v.MaxShots
	out.Cost.ShotReviewActions = v.MaxShots
	out.Cost.LocalOperations = out.Cost.CandidateRegistrations + out.Cost.HumanActions + out.Cost.ScriptActions + out.Cost.RedoActions + out.Cost.ShotRequirementActions + out.Cost.ShotProposalActions + out.Cost.ShotApplyActions + out.Cost.ShotReviewActions
	if out.Cost.ProviderOperations > v.Budget.MaxProviderOperations || out.Cost.OutputTokens > v.Budget.MaxOutputTokens || out.Cost.LocalOperations > v.Budget.MaxLocalOperations {
		return out, E("research_method_budget_exceeded", "论点、大纲、章节、已选择转译和重做合计超过本次明确预算；不会自动扩容")
	}
	raw, _ := json.Marshal(out)
	out.Digest = ScriptHash(string(raw))
	return out, nil
}
func (v *ResearchMethodInputV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodInputV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"schemaVersion", "topic", "audience", "goal", "language", "constraints", "protectedText", "targetCharacters", "maxSections", "maxShots", "sources", "noSources", "deliverables", "modelLimits", "budget"}, nil)
}
func (v *ResearchMethodBudgetV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodBudgetV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"maxProviderOperations", "maxOutputTokens", "maxLocalOperations", "maxDurationSeconds", "maxConcurrent", "maxRedo"}, nil)
}
func (v *ResearchMethodModelLimitsV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodModelLimitsV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"claimsTokens", "outlineTokens", "sectionTokens", "spokenTokens", "shotTokens", "revisionTokens"}, nil)
}
func (v *ResearchMethodDeliverablesV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodDeliverablesV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"spokenScript", "shotScript"}, nil)
}
