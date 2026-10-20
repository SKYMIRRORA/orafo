package domain

import (
	"encoding/json"
	"reflect"
	"strings"
)

type ResearchMethodSourceRebaseV1 struct {
	Sources   []ResearchMethodSourceRefV1 `json:"sources"`
	NoSources bool                        `json:"noSources"`
}
type ResearchMethodTextImportV1 struct {
	Kind     string                                  `json:"kind"`
	ScriptID string                                  `json:"scriptId"`
	Revision int64                                   `json:"revision"`
	SHA256   string                                  `json:"sha256"`
	Sections []ResearchMethodSectionBlocksV1         `json:"sections,omitempty"`
	Mappings []ResearchMethodTranslationMapRequestV1 `json:"mappings,omitempty"`
}
type ResearchMethodRefreshRequestV1 struct {
	Action    ResearchMethodActionV1        `json:"action"`
	Kind      string                        `json:"kind"`
	Sources   *ResearchMethodSourceRebaseV1 `json:"sources,omitempty"`
	Text      *ResearchMethodTextImportV1   `json:"text,omitempty"`
	Confirmed bool                          `json:"confirmed"`
	Reason    string                        `json:"reason"`
}

func (v ResearchMethodRefreshRequestV1) Validate() error {
	if e := v.Action.Validate(); e != nil {
		return e
	}
	if !v.Confirmed || !researchText(v.Reason, 4000, false) {
		return E("research_human_review_required", "请明确确认本次资料或稿件更新及失效范围")
	}
	switch v.Kind {
	case "sources.rebase":
		if v.Sources == nil || v.Text != nil || v.Sources.Sources == nil || len(v.Sources.Sources) > ResearchMethodMaxSourcesV1 || v.Sources.NoSources != (len(v.Sources.Sources) == 0) {
			return E("research_source_invalid", "资料更新必须明确完整集合或无资料声明")
		}
		for _, s := range v.Sources.Sources {
			if e := s.Validate(); e != nil {
				return e
			}
		}
	case "text.import":
		if v.Text == nil || v.Sources != nil || !ValidProjectRecipeID(v.Text.ScriptID) || v.Text.Revision < 1 || !ValidSHA256(v.Text.SHA256) {
			return E("research_draft_invalid", "导入必须明确原稿身份、实际修订与完整字节校验")
		}
		t := v.Text
		if t.Kind == "article" {
			if len(t.Sections) < 1 || t.Mappings != nil {
				return E("research_draft_invalid", "正文导入需完整章节映射")
			}
		} else if t.Kind == "spoken-script" || t.Kind == "shot-script" {
			if len(t.Mappings) < 1 || t.Sections != nil {
				return E("research_translation_invalid", "转译导入需完整原段落映射")
			}
		} else {
			return E("research_draft_invalid", "未知导入稿件类型")
		}
	default:
		return E("research_action_invalid", "未知资料或稿件更新动作")
	}
	return nil
}
func (v *ResearchMethodRefreshRequestV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodRefreshRequestV1
	if e := DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"action", "kind", "confirmed", "reason"}, []string{"sources", "text"}); e != nil {
		return e
	}
	return v.Validate()
}
func (v *ResearchMethodSourceRebaseV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodSourceRebaseV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"sources", "noSources"}, nil)
}
func (v *ResearchMethodTextImportV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodTextImportV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"kind", "scriptId", "revision", "sha256"}, []string{"sections", "mappings"})
}

// Only the source list may change. Every admitted spending/size/output limit
// remains byte-for-byte the author's original choice.
func CompileResearchMethodSourceRebaseV1(before ResearchMethodInitialPlanV1, in ResearchMethodRefreshRequestV1, sources []ResearchMethodSourceSnapshotV1) (ResearchMethodInitialPlanV1, error) {
	if e := in.Validate(); e != nil {
		return ResearchMethodInitialPlanV1{}, e
	}
	if in.Kind != "sources.rebase" || in.Action.SourcesDigest != before.SourcesDigest {
		return ResearchMethodInitialPlanV1{}, E("research_source_changed", "原资料版本与本次更新不一致")
	}
	input := before.Input
	input.Sources = in.Sources.Sources
	input.NoSources = in.Sources.NoSources
	after, e := CompileResearchMethodInitialPlanV1(input, sources)
	if e != nil {
		return after, e
	}
	if reflect.DeepEqual(after, before) {
		return after, E("research_source_no_change", "资料集合与选区没有变化")
	}
	return after, nil
}

// The caller obtains pin from the actual same-branch Script and proves that its
// identity appeared in a saved revision of this invocation. No body is accepted
// from the client, and importing never creates an author-review proof.
func CompileResearchMethodTextImportV1(plan ResearchMethodInitialPlanV1, before ResearchMethodWorkingStateV1, in ResearchMethodRefreshRequestV1, pin ResearchMethodTextPinV1) (out ResearchMethodWorkingStateV1, e error) {
	if e = in.Validate(); e != nil {
		return
	}
	if in.Kind != "text.import" || in.Action.SourcesDigest != plan.SourcesDigest {
		e = E("research_source_changed", "原资料版本不同")
		return
	}
	if e = before.Validate(plan); e != nil {
		return
	}
	if e = pin.Validate(); e != nil {
		return
	}
	if pin.ScriptID != in.Text.ScriptID || pin.BranchID != in.Action.BranchID || pin.Revision != in.Text.Revision || pin.SHA256 != in.Text.SHA256 {
		e = E("research_draft_stale", "实际原稿与本次选择的修订或字节不一致")
		return
	}
	b, _ := json.Marshal(before)
	if e = json.Unmarshal(b, &out); e != nil {
		return
	}
	if in.Text.Kind == "article" {
		if before.Outline == nil || before.OutlineReview == nil {
			e = E("research_human_review_required", "请先核对当前资料、论断与大纲，再映射实际正文")
			return
		}
		if before.Draft != nil && before.Draft.Text.ScriptID != pin.ScriptID {
			e = E("research_text_scope_conflict", "不能用其他稿件替换当前原稿身份")
			return
		}
		if len(in.Text.Sections) != len(before.Outline.Sections) {
			e = E("research_draft_invalid", "导入稿需映射全部当前章节")
			return
		}
		ordered := []string{}
		for i, s := range in.Text.Sections {
			if s.SectionID != before.Outline.Sections[i].ID || len(s.BlockIDs) == 0 {
				e = E("research_draft_invalid", "章节身份或顺序不一致")
				return
			}
			ordered = append(ordered, s.BlockIDs...)
		}
		if len(ordered) != len(pin.Document.Blocks) {
			e = E("research_draft_invalid", "导入稿仍有未映射或重复段落")
			return
		}
		for i, b := range pin.Document.Blocks {
			if ordered[i] != b.ID {
				e = E("research_draft_invalid", "章节映射不能重排、遗漏或重复原稿段落")
				return
			}
		}
		if plan.Input.ProtectedText != "" && !strings.Contains(ScriptText(pin.Document), plan.Input.ProtectedText) {
			e = E("research_protected_text_changed", "实际修订缺少本次明确保护的原句")
			return
		}
		out.Draft = &ResearchMethodDraftV1{SchemaVersion: 1, OutlineDigest: ResearchMethodOutlineDigestV1(*before.Outline), Text: pin, Sections: in.Text.Sections, Claims: []ResearchMethodClaimPlacementV1{}, OmittedClaims: []ResearchMethodClaimOmissionV1{}}
		out.DraftReview = nil
		out.TranslationReviews = []ResearchMethodTranslationReviewV1{}
	} else {
		if before.Draft == nil || before.DraftReview == nil {
			e = E("research_human_review_required", "转译导入前请先重新核对当前完整正文")
			return
		}
		for _, t := range before.Translations {
			if t.Kind == in.Text.Kind && t.Text.ScriptID != pin.ScriptID {
				e = E("research_text_scope_conflict", "不能替换原转译稿身份")
				return
			}
		}
		t := ResearchMethodTranslationV1{SchemaVersion: 1, Kind: in.Text.Kind, SourceDraftDigest: ResearchMethodDraftDigestV1(*before.Draft), Text: pin, Mappings: []ResearchMethodTranslationMappingV1{}}
		for _, m := range in.Text.Mappings {
			found := false
			for _, b := range before.Draft.Text.Document.Blocks {
				if b.ID == m.SourceBlockID {
					t.Mappings = append(t.Mappings, ResearchMethodTranslationMappingV1{SourceBlockID: b.ID, SourceRevision: b.ContentRevision, SourceSHA256: ScriptHash(b.Text), TargetBlockIDs: m.TargetBlockIDs, Reason: m.Reason})
					found = true
					break
				}
			}
			if !found {
				e = E("research_translation_stale", "映射的原段落已不存在")
				return
			}
		}
		if e = t.Validate(*before.Draft, plan.Input); e != nil {
			return
		}
		if plan.Input.ProtectedText != "" && strings.Contains(ScriptText(before.Draft.Text.Document), plan.Input.ProtectedText) && !strings.Contains(ScriptText(pin.Document), plan.Input.ProtectedText) {
			e = E("research_protected_text_changed", "转译修订缺少本次保护的原句")
			return
		}
		out = ApplyResearchMethodTranslationV1(out, t)
	}
	if ResearchMethodWorkingStateDigestV1(out) == ResearchMethodWorkingStateDigestV1(before) {
		e = E("research_text_no_change", "原稿、映射与审核状态没有变化")
		return
	}
	e = out.Validate(plan)
	return
}
