package domain

type ResearchMethodTranslationCommitV1 struct {
	Kind                    string                                  `json:"kind"`
	BeforeTranslationDigest string                                  `json:"beforeTranslationDigest"`
	SourceDraftDigest       string                                  `json:"sourceDraftDigest"`
	Mappings                []ResearchMethodTranslationMapRequestV1 `json:"mappings"`
	MeaningReviewed         bool                                    `json:"meaningReviewed"`
	UncertaintyReviewed     bool                                    `json:"uncertaintyReviewed"`
	OmissionsReviewed       bool                                    `json:"omissionsReviewed"`
	Reason                  string                                  `json:"reason"`
}

func (v ResearchMethodTranslationCommitV1) Validate() error {
	if (v.Kind != "spoken-script" && v.Kind != "shot-script") || !ValidSHA256(v.BeforeTranslationDigest) || !ValidSHA256(v.SourceDraftDigest) || v.Mappings == nil || !v.MeaningReviewed || !v.UncertaintyReviewed || !v.OmissionsReviewed || !researchText(v.Reason, 8000, false) {
		return E("research_human_review_required", "请对照当前全文逐段核对含义、原不确定性及省略，并明确确认")
	}
	return nil
}
func (v *ResearchMethodTranslationCommitV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodTranslationCommitV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"kind", "beforeTranslationDigest", "sourceDraftDigest", "mappings", "meaningReviewed", "uncertaintyReviewed", "omissionsReviewed", "reason"}, nil)
}

func researchCommitTranslation(actor string, plan ResearchMethodInitialPlanV1, w *ResearchMethodWorkingStateV1, v ResearchMethodTranslationCommitV1) error {
	if e := v.Validate(); e != nil {
		return e
	}
	if w.Draft == nil || w.DraftReview == nil || v.SourceDraftDigest != ResearchMethodDraftDigestV1(*w.Draft) {
		return E("research_human_review_required", "原正文已变化，先核对当前全文再审转译")
	}
	index := -1
	for i, t := range w.Translations {
		if t.Kind == v.Kind {
			index = i
		}
	}
	if index < 0 {
		return E("research_translation_stale", "尚未读取实际保存的转译稿")
	}
	t := w.Translations[index]
	if ResearchMethodTranslationDigestV1(t) != v.BeforeTranslationDigest {
		return E("research_translation_stale", "转译稿或其原文映射已变化")
	}
	t.SourceDraftDigest = v.SourceDraftDigest
	t.Mappings = []ResearchMethodTranslationMappingV1{}
	for _, m := range v.Mappings {
		found := false
		for _, b := range w.Draft.Text.Document.Blocks {
			if b.ID == m.SourceBlockID {
				found = true
				t.Mappings = append(t.Mappings, ResearchMethodTranslationMappingV1{SourceBlockID: b.ID, SourceRevision: b.ContentRevision, SourceSHA256: ScriptHash(b.Text), TargetBlockIDs: m.TargetBlockIDs, Reason: m.Reason})
				break
			}
		}
		if !found {
			return E("research_translation_stale", "原文映射引用了当前稿中不存在的段落")
		}
	}
	if e := t.Validate(*w.Draft, plan.Input); e != nil {
		return e
	}
	r := ResearchMethodTranslationReviewV1{TranslationDigest: ResearchMethodTranslationDigestV1(t), ActorID: actor, MeaningReviewed: v.MeaningReviewed, UncertaintyReviewed: v.UncertaintyReviewed, OmissionsReviewed: v.OmissionsReviewed, Reason: v.Reason}
	if e := r.Validate(t); e != nil {
		return e
	}
	*w = ApplyResearchMethodTranslationV1(*w, t)
	w.TranslationReviews = append(w.TranslationReviews, r)
	return nil
}

func validateResearchTranslations(plan ResearchMethodInitialPlanV1, w ResearchMethodWorkingStateV1) error {
	kinds := map[string]bool{}
	scripts := map[string]bool{}
	byDigest := map[string]ResearchMethodTranslationV1{}
	for _, t := range w.Translations {
		if w.Draft == nil || t.SchemaVersion != 1 || kinds[t.Kind] || scripts[t.Text.ScriptID] || t.Text.ScriptID == w.Draft.Text.ScriptID || t.Text.BranchID != w.Draft.Text.BranchID || !ValidSHA256(t.SourceDraftDigest) || t.Mappings == nil {
			return E("research_record_unverifiable", "转译稿固定身份或映射集合无法核对")
		}
		if (t.Kind != "spoken-script" && t.Kind != "shot-script") || (t.Kind == "spoken-script" && !plan.Input.Deliverables.SpokenScript) || (t.Kind == "shot-script" && !plan.Input.Deliverables.ShotScript) {
			return E("research_record_unverifiable", "原计划没有此转译类型")
		}
		if e := t.Text.Validate(); e != nil {
			return e
		}
		kinds[t.Kind] = true
		scripts[t.Text.ScriptID] = true
		byDigest[ResearchMethodTranslationDigestV1(t)] = t
	}
	seen := map[string]bool{}
	for _, r := range w.TranslationReviews {
		t, ok := byDigest[r.TranslationDigest]
		if !ok || seen[r.TranslationDigest] || w.DraftReview == nil {
			return E("research_human_review_required", "旧转译确认没有当前已核对的全文和转译稿")
		}
		if e := t.Validate(*w.Draft, plan.Input); e != nil {
			return e
		}
		if e := r.Validate(t); e != nil {
			return e
		}
		seen[r.TranslationDigest] = true
	}
	return nil
}
