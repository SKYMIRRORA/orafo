package domain

import "encoding/json"

type ResearchMethodTranslationMappingV1 struct {
	SourceBlockID  string   `json:"sourceBlockId"`
	SourceRevision int64    `json:"sourceRevision"`
	SourceSHA256   string   `json:"sourceSha256"`
	TargetBlockIDs []string `json:"targetBlockIds"`
	Reason         string   `json:"reason"`
}
type ResearchMethodTranslationV1 struct {
	SchemaVersion     int                                  `json:"schemaVersion"`
	Kind              string                               `json:"kind"`
	SourceDraftDigest string                               `json:"sourceDraftDigest"`
	Text              ResearchMethodTextPinV1              `json:"text"`
	Mappings          []ResearchMethodTranslationMappingV1 `json:"mappings"`
}

func ResearchMethodTranslationDigestV1(v ResearchMethodTranslationV1) string {
	raw, _ := json.Marshal(v)
	return ScriptHash(string(raw))
}
func (v ResearchMethodTranslationV1) Validate(d ResearchMethodDraftV1, in ResearchMethodInputV1) error {
	if e := v.Text.Validate(); e != nil {
		return e
	}
	if e := d.Text.Validate(); e != nil {
		return e
	}
	if v.SchemaVersion != 1 || v.SourceDraftDigest != ResearchMethodDraftDigestV1(d) || v.Text.ScriptID == d.Text.ScriptID || v.Text.BranchID != d.Text.BranchID || len(v.Mappings) != len(d.Text.Document.Blocks) {
		return E("research_translation_stale", "转译必须绑定当前原正文，并保存为同方案独立稿件")
	}
	switch v.Kind {
	case "spoken-script":
		if !in.Deliverables.SpokenScript {
			return E("research_translation_unplanned", "原计划未选择口播稿")
		}
	case "shot-script":
		if !in.Deliverables.ShotScript {
			return E("research_translation_unplanned", "原计划未选择分镜脚本")
		}
	default:
		return E("research_translation_invalid", "转译类型无效")
	}
	original := map[string]ScriptBlock{}
	for _, b := range d.Text.Document.Blocks {
		original[b.ID] = b
	}
	targets := map[string]bool{}
	for _, b := range v.Text.Document.Blocks {
		targets[b.ID] = false
	}
	for _, m := range v.Mappings {
		b, ok := original[m.SourceBlockID]
		if !ok || m.SourceRevision != b.ContentRevision || m.SourceSHA256 != ScriptHash(b.Text) || m.TargetBlockIDs == nil || !researchText(m.Reason, 4000, false) {
			return E("research_translation_stale", "每个原段落需当前字节、唯一映射和具体转译或省略说明")
		}
		delete(original, m.SourceBlockID)
		seen := map[string]bool{}
		for _, id := range m.TargetBlockIDs {
			if _, ok := targets[id]; !ok || seen[id] {
				return E("research_translation_invalid", "转译映射指向不存在或重复的目标段落")
			}
			seen[id] = true
			targets[id] = true
		}
	}
	for _, covered := range targets {
		if !covered {
			return E("research_translation_invalid", "仍有转译正文未关联任何原文范围")
		}
	}
	return nil
}

type ResearchMethodTranslationReviewV1 struct {
	TranslationDigest   string `json:"translationDigest"`
	ActorID             string `json:"actorId"`
	MeaningReviewed     bool   `json:"meaningReviewed"`
	UncertaintyReviewed bool   `json:"uncertaintyReviewed"`
	OmissionsReviewed   bool   `json:"omissionsReviewed"`
	Reason              string `json:"reason"`
}

func (v ResearchMethodTranslationReviewV1) Validate(t ResearchMethodTranslationV1) error {
	if v.TranslationDigest != ResearchMethodTranslationDigestV1(t) || !ValidProjectRecipeID(v.ActorID) || !v.MeaningReviewed || !v.UncertaintyReviewed || !v.OmissionsReviewed || !researchText(v.Reason, 8000, false) {
		return E("research_human_review_required", "请逐段核对转译含义、原不确定性和明确省略；模型候选不能自行确认")
	}
	return nil
}
