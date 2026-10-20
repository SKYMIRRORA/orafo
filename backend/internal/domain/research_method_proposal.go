package domain

import (
	"encoding/json"
	"reflect"
)

// A model can only offer one typed candidate. It cannot submit a human review,
// create a Script, write an entity, publish a package, or introduce a new source.
type ResearchMethodModelRequestV1 struct {
	Action        ResearchMethodActionV1 `json:"action"`
	SessionID     string                 `json:"sessionId"`
	Stage         string                 `json:"stage"`
	SectionID     string                 `json:"sectionId"`
	Instruction   string                 `json:"instruction"`
	WorkingDigest string                 `json:"workingDigest"`
	ReplacesRunID string                 `json:"replacesRunId"`
}

func (v ResearchMethodModelRequestV1) Validate() error {
	if e := v.Action.Validate(); e != nil {
		return e
	}
	if !ValidProjectRecipeID(v.SessionID) || !ValidSHA256(v.WorkingDigest) || !researchText(v.Instruction, 8000, true) || (v.ReplacesRunID != "" && !ValidProjectRecipeID(v.ReplacesRunID)) {
		return E("research_model_invalid", "本次模型提案需要原范围、当前输入与明确修改说明")
	}
	switch v.Stage {
	case "claims", "outline", "spoken-script", "shot-script":
		if v.SectionID != "" {
			return E("research_model_invalid", "本次阶段不能隐藏指定章节")
		}
	case "section":
		if !ValidProjectRecipeID(v.SectionID) {
			return E("research_model_invalid", "正文提案需要明确一章")
		}
	default:
		return E("research_model_invalid", "未实现的模型提案阶段")
	}
	return nil
}
func (v *ResearchMethodModelRequestV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodModelRequestV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"action", "sessionId", "stage", "sectionId", "instruction", "workingDigest", "replacesRunId"}, nil)
}

// Renderer input includes selected bytes only. Raw provided-source fields and
// unselected original text intentionally have no slot in this model contract.
type ResearchMethodModelSourceV1 struct {
	ID             string `json:"id"`
	SourceDigest   string `json:"sourceDigest"`
	Label          string `json:"label"`
	Kind           string `json:"kind"`
	Text           string `json:"text"`
	OriginalSHA256 string `json:"originalSHA256"`
	SelectedSHA256 string `json:"selectedSHA256"`
	Start          int    `json:"start"`
	End            int    `json:"end"`
	OffsetUnit     string `json:"offsetUnit"`
}
type ResearchMethodModelMaterialV1 struct {
	SchemaVersion    int                           `json:"schemaVersion"`
	Request          ResearchMethodModelRequestV1  `json:"request"`
	Topic            string                        `json:"topic"`
	Audience         string                        `json:"audience"`
	Goal             string                        `json:"goal"`
	Language         string                        `json:"language"`
	Constraints      string                        `json:"constraints"`
	ProtectedText    string                        `json:"protectedText"`
	TargetCharacters int                           `json:"targetCharacters"`
	MaxSections      int                           `json:"maxSections"`
	Sources          []ResearchMethodModelSourceV1 `json:"sources"`
	NoSources        bool                          `json:"noSources"`
	Claims           []ResearchMethodClaimV1       `json:"claims"`
	ClaimReviews     []ResearchMethodClaimReviewV1 `json:"claimReviews"`
	Outline          *ResearchMethodOutlineV1      `json:"outline,omitempty"`
	Draft            *ResearchMethodDraftV1        `json:"draft,omitempty"`
	MaxOutputTokens  int                           `json:"maxOutputTokens"`
	Digest           string                        `json:"digest"`
}

func CompileResearchMethodModelMaterialV1(plan ResearchMethodInitialPlanV1, w ResearchMethodWorkingStateV1, in ResearchMethodModelRequestV1) (ResearchMethodModelMaterialV1, error) {
	var out ResearchMethodModelMaterialV1
	if e := in.Validate(); e != nil {
		return out, e
	}
	if e := w.Validate(plan); e != nil {
		return out, e
	}
	actual, e := CompileResearchMethodInitialPlanV1(plan.Input, plan.Sources)
	if e != nil {
		return out, e
	}
	if !reflect.DeepEqual(actual, plan) || in.WorkingDigest != ResearchMethodWorkingStateDigestV1(w) || in.Action.SourcesDigest != plan.SourcesDigest {
		return out, E("research_source_changed", "模型提案只能使用当前已固定输入")
	}
	tokens := 0
	switch in.Stage {
	case "claims":
		tokens = plan.Input.ModelLimits.ClaimsTokens
	case "outline":
		tokens = plan.Input.ModelLimits.OutlineTokens
		check, e := CheckResearchMethodClaimsV1(w.Claims, w.ClaimReviews, plan.Sources, plan.Input.NoSources)
		if e != nil {
			return out, e
		}
		if len(w.Claims) == 0 || len(check.NeedsReview) > 0 {
			return out, E("research_human_review_required", "大纲建议之前需明确核对当前论断")
		}
	case "section":
		tokens = plan.Input.ModelLimits.SectionTokens
		if w.Outline == nil || w.OutlineReview == nil {
			return out, E("research_human_review_required", "正文建议之前需核对当前大纲")
		}
		found := false
		for _, s := range w.Outline.Sections {
			found = found || s.ID == in.SectionID
		}
		if !found {
			return out, E("research_model_invalid", "本次正文不属于已确认大纲章节")
		}
	case "spoken-script", "shot-script":
		if in.Stage == "spoken-script" && !plan.Input.Deliverables.SpokenScript || in.Stage == "shot-script" && !plan.Input.Deliverables.ShotScript {
			return out, E("research_translation_unplanned", "原计划没有选择此转译")
		}
		if w.Draft == nil || w.DraftReview == nil {
			return out, E("research_human_review_required", "转译建议之前需要完整当前原文确认")
		}
		if in.Stage == "spoken-script" && plan.Input.Deliverables.SpokenScript {
			tokens = plan.Input.ModelLimits.SpokenTokens
		}
		if in.Stage == "shot-script" && plan.Input.Deliverables.ShotScript {
			tokens = plan.Input.ModelLimits.ShotTokens
		}
	}
	if tokens == 0 {
		return out, E("research_model_unplanned", "此阶段在原计划选择手工完成，没有模型请求授权")
	}
	if in.ReplacesRunID != "" {
		if plan.Input.Budget.MaxRedo == 0 {
			return out, E("research_budget_exhausted", "原计划没有重做额度")
		}
		tokens = plan.Input.ModelLimits.RevisionTokens
	}
	if tokens == 0 {
		return out, E("research_model_unplanned", "此类工作在原计划选择手工完成，没有模型请求授权")
	}
	out = ResearchMethodModelMaterialV1{SchemaVersion: 1, Request: in, Topic: plan.Input.Topic, Audience: plan.Input.Audience, Goal: plan.Input.Goal, Language: plan.Input.Language, Constraints: plan.Input.Constraints, ProtectedText: plan.Input.ProtectedText, TargetCharacters: plan.Input.TargetCharacters, MaxSections: plan.Input.MaxSections, Sources: []ResearchMethodModelSourceV1{}, NoSources: plan.Input.NoSources, Claims: []ResearchMethodClaimV1{}, ClaimReviews: []ResearchMethodClaimReviewV1{}, MaxOutputTokens: tokens}
	for _, s := range plan.Sources {
		out.Sources = append(out.Sources, ResearchMethodModelSourceV1{ID: s.Source.SourceID, SourceDigest: s.Digest, Label: s.Source.Label, Kind: s.Source.Kind, Text: s.Text, OriginalSHA256: s.OriginalSHA256, SelectedSHA256: s.SHA256, Start: s.Start, End: s.End, OffsetUnit: "unicode_scalar"})
	}
	if in.Stage != "claims" {
		out.Claims = w.Claims
		out.ClaimReviews = w.ClaimReviews
	}
	if in.Stage == "section" || in.Stage == "spoken-script" || in.Stage == "shot-script" {
		out.Outline = w.Outline
		out.Draft = w.Draft
	}
	// Refuse overlong complete inputs before dispatch. This is an explicit byte
	// limit, not an approximate model context claim or a silent truncation.
	if len(researchModelJSON(out)) > 2*ScriptFileMaxBytes {
		return ResearchMethodModelMaterialV1{}, E("research_model_input_too_large", "当前完整来源和已存稿超过模型材料上限，请明确缩小资料范围或手工完成；未截断")
	}
	out.Digest = ScriptHash(string(researchModelJSON(out)))
	return out, nil
}
func researchModelJSON(v any) []byte { b, _ := json.Marshal(v); return b }

type ResearchMethodClaimsProposalV1 struct {
	Claims []ResearchMethodProposedClaimV1 `json:"claims"`
	Notes  []string                        `json:"notes"`
}
type ResearchMethodProposedClaimV1 struct {
	ID            string                             `json:"id"`
	Kind          string                             `json:"kind"`
	Text          string                             `json:"text"`
	Qualification string                             `json:"qualification"`
	Evidence      []ResearchMethodProposedEvidenceV1 `json:"evidence"`
}
type ResearchMethodProposedEvidenceV1 struct {
	Relation   string `json:"relation"`
	SourceID   string `json:"sourceId"`
	Start      int    `json:"start"`
	End        int    `json:"end"`
	Quote      string `json:"quote"`
	OffsetUnit string `json:"offsetUnit"`
}

// Digests and saved revisions are computed from admitted bytes by the server,
// never guessed by a language model. Exact quote/range validation is retained.
func (v ResearchMethodProposedClaimV1) Resolve(sources []ResearchMethodSourceSnapshotV1) (ResearchMethodClaimV1, error) {
	out := ResearchMethodClaimV1{ID: v.ID, Kind: v.Kind, Text: v.Text, Qualification: v.Qualification, Evidence: []ResearchMethodClaimEvidenceV1{}}
	if v.Evidence == nil {
		return out, E("research_proposal_invalid", "模型论断必须明确证据集合")
	}
	lookup := map[string]ResearchMethodSourceSnapshotV1{}
	for _, s := range sources {
		lookup[s.Source.SourceID] = s
	}
	for _, e := range v.Evidence {
		s, ok := lookup[e.SourceID]
		if !ok {
			return out, E("research_proposal_invalid", "模型引用了未授权的来源")
		}
		out.Evidence = append(out.Evidence, ResearchMethodClaimEvidenceV1{Relation: e.Relation, Anchor: ResearchMethodEvidenceAnchorV1{SourceID: e.SourceID, SourceDigest: s.Digest, Start: e.Start, End: e.End, Quote: e.Quote, SHA256: ScriptHash(e.Quote), OffsetUnit: e.OffsetUnit}})
	}
	return out, out.Validate(sources)
}
func (v *ResearchMethodProposedClaimV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodProposedClaimV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"id", "kind", "text", "qualification", "evidence"}, nil)
}
func (v *ResearchMethodProposedEvidenceV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodProposedEvidenceV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"relation", "sourceId", "start", "end", "quote", "offsetUnit"}, nil)
}

type ResearchMethodOutlineProposalV1 struct {
	Title         string                           `json:"title"`
	Sections      []ResearchMethodOutlineSectionV1 `json:"sections"`
	OmittedClaims []ResearchMethodClaimOmissionV1  `json:"omittedClaims"`
	Notes         []string                         `json:"notes"`
}
type ResearchMethodSectionProposalV1 struct {
	Paragraphs    []ResearchMethodParagraphV1         `json:"paragraphs"`
	Claims        []ResearchMethodProposedPlacementV1 `json:"claims"`
	OmittedClaims []ResearchMethodClaimOmissionV1     `json:"omittedClaims"`
	Notes         []string                            `json:"notes"`
}

// Proposed paragraph anchors have no saved Script revision. Only an actual
// later command and explicit human mapping can create saved-document anchors.
type ResearchMethodProposedPlacementV1 struct {
	ClaimID    string `json:"claimId"`
	BlockID    string `json:"blockId"`
	Start      int    `json:"start"`
	End        int    `json:"end"`
	Quote      string `json:"quote"`
	OffsetUnit string `json:"offsetUnit"`
}

func (v *ResearchMethodProposedPlacementV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodProposedPlacementV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"claimId", "blockId", "start", "end", "quote", "offsetUnit"}, nil)
}

type ResearchMethodTranslationProposalV1 struct {
	Paragraphs []ResearchMethodParagraphV1       `json:"paragraphs"`
	Mappings   []ResearchMethodProposedMappingV1 `json:"mappings"`
	Notes      []string                          `json:"notes"`
}
type ResearchMethodProposedMappingV1 struct {
	SourceBlockID  string   `json:"sourceBlockId"`
	TargetBlockIDs []string `json:"targetBlockIds"`
	Reason         string   `json:"reason"`
}

func (v *ResearchMethodProposedMappingV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodProposedMappingV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"sourceBlockId", "targetBlockIds", "reason"}, nil)
}

type ResearchMethodProposalV1 struct {
	SchemaVersion int                                  `json:"schemaVersion"`
	Stage         string                               `json:"stage"`
	Claims        *ResearchMethodClaimsProposalV1      `json:"claims,omitempty"`
	Outline       *ResearchMethodOutlineProposalV1     `json:"outline,omitempty"`
	Section       *ResearchMethodSectionProposalV1     `json:"section,omitempty"`
	Translation   *ResearchMethodTranslationProposalV1 `json:"translation,omitempty"`
}

func (v *ResearchMethodProposalV1) UnmarshalJSON(raw []byte) error {
	var kind struct {
		Stage string `json:"stage"`
	}
	if e := json.Unmarshal(raw, &kind); e != nil {
		return e
	}
	keys := []string{"schemaVersion", "stage"}
	switch kind.Stage {
	case "claims":
		keys = append(keys, "claims")
	case "outline":
		keys = append(keys, "outline")
	case "section":
		keys = append(keys, "section")
	case "spoken-script", "shot-script":
		keys = append(keys, "translation")
	default:
		return E("research_proposal_invalid", "模型结果没有支持的提案类型")
	}
	type plain ResearchMethodProposalV1
	return DecodeTextRevisionObjectStrict(raw, (*plain)(v), keys, nil)
}
func (v *ResearchMethodClaimsProposalV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodClaimsProposalV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"claims", "notes"}, nil)
}
func (v *ResearchMethodOutlineProposalV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodOutlineProposalV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"title", "sections", "omittedClaims", "notes"}, nil)
}
func (v *ResearchMethodSectionProposalV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodSectionProposalV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"paragraphs", "claims", "omittedClaims", "notes"}, nil)
}
func (v *ResearchMethodTranslationProposalV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodTranslationProposalV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"paragraphs", "mappings", "notes"}, nil)
}
