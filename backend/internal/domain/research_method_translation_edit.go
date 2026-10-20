package domain

import (
	"encoding/json"
	"reflect"
	"strings"
)

type ResearchMethodTranslationMapRequestV1 struct {
	SourceBlockID  string   `json:"sourceBlockId"`
	TargetBlockIDs []string `json:"targetBlockIds"`
	Reason         string   `json:"reason"`
}
type ResearchMethodTranslationRequestV1 struct {
	Action                  ResearchMethodActionV1                  `json:"action"`
	Kind                    string                                  `json:"kind"`
	SourceDraftDigest       string                                  `json:"sourceDraftDigest"`
	BeforeTranslationDigest string                                  `json:"beforeTranslationDigest"`
	Paragraphs              []ResearchMethodParagraphV1             `json:"paragraphs"`
	Mappings                []ResearchMethodTranslationMapRequestV1 `json:"mappings"`
	Confirmed               bool                                    `json:"confirmed"`
	Reason                  string                                  `json:"reason"`
}

func (v ResearchMethodTranslationRequestV1) Validate() error {
	if e := v.Action.Validate(); e != nil {
		return e
	}
	if (v.Kind != "spoken-script" && v.Kind != "shot-script") || !ValidSHA256(v.SourceDraftDigest) || (v.BeforeTranslationDigest != "" && !ValidSHA256(v.BeforeTranslationDigest)) || len(v.Paragraphs) < 1 || len(v.Paragraphs) > 100 || v.Mappings == nil || !v.Confirmed || !researchText(v.Reason, 4000, false) {
		return E("research_translation_invalid", "请明确当前全文、转译类型、完整段落与原文映射，再确认保存；保存不代替逐段核对")
	}
	seen, size := map[string]bool{}, 0
	for _, p := range v.Paragraphs {
		if !ValidProjectRecipeID(p.ID) || seen[p.ID] || !researchText(p.Text, ScriptFileMaxBytes, false) {
			return E("research_translation_invalid", "转译段落身份重复或正文不完整")
		}
		seen[p.ID] = true
		size += len(p.Text)
	}
	if size > ScriptFileMaxBytes {
		return E("research_text_too_large", "转译稿超过原文稿上限，未截断")
	}
	for _, m := range v.Mappings {
		if !ValidProjectRecipeID(m.SourceBlockID) || m.TargetBlockIDs == nil || !researchText(m.Reason, 4000, false) {
			return E("research_translation_invalid", "每个原段落需明确转译或省略理由")
		}
	}
	return nil
}
func (v *ResearchMethodTranslationRequestV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodTranslationRequestV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"action", "kind", "sourceDraftDigest", "beforeTranslationDigest", "paragraphs", "mappings", "confirmed", "reason"}, nil)
}
func (v *ResearchMethodTranslationMapRequestV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodTranslationMapRequestV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"sourceBlockId", "targetBlockIds", "reason"}, nil)
}

type ResearchMethodTranslationPlanV1 struct {
	SchemaVersion   int                                `json:"schemaVersion"`
	Request         ResearchMethodTranslationRequestV1 `json:"request"`
	EntityID        string                             `json:"entityId"`
	ScriptID        string                             `json:"scriptId"`
	Create          bool                               `json:"create"`
	BeforeDigest    string                             `json:"beforeDigest"`
	After           ResearchMethodTranslationV1        `json:"after"`
	AfterDigest     string                             `json:"afterDigest"`
	Changes         []ResearchMethodTextChangeV1       `json:"changes"`
	LocalOperations int                                `json:"localOperations"`
	Digest          string                             `json:"digest"`
}

func (v *ResearchMethodTranslationPlanV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodTranslationPlanV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"schemaVersion", "request", "entityId", "scriptId", "create", "beforeDigest", "after", "afterDigest", "changes", "localOperations", "digest"}, nil)
}

// A translation is a distinct original Script. IDs are derived only from the
// author's saved action identity, never generated during a read or preview.
func CompileResearchMethodTranslationV1(plan ResearchMethodInitialPlanV1, w ResearchMethodWorkingStateV1, in ResearchMethodTranslationRequestV1) (out ResearchMethodTranslationPlanV1, e error) {
	out = ResearchMethodTranslationPlanV1{SchemaVersion: 1, Request: in, BeforeDigest: in.BeforeTranslationDigest, Changes: []ResearchMethodTextChangeV1{}, LocalOperations: 1}
	if e = in.Validate(); e != nil {
		return
	}
	if e = w.Validate(plan); e != nil {
		return
	}
	if w.Draft == nil || w.DraftReview == nil || in.SourceDraftDigest != ResearchMethodDraftDigestV1(*w.Draft) || in.Action.SourcesDigest != plan.SourcesDigest {
		e = E("research_human_review_required", "转译前请先核对当前完整正文、论断和限制")
		return
	}
	out.ScriptID = ResearchMethodDerivedID(in.Action.InvocationID, "script", in.Kind+"/"+in.Action.MessageID)
	var old *ResearchMethodTranslationV1
	for _, v := range w.Translations {
		if v.Kind == in.Kind {
			copy := v
			old = &copy
			out.ScriptID = v.Text.ScriptID
		}
	}
	out.EntityID = ResearchMethodDerivedID(out.ScriptID, "entity", in.Kind)
	out.Create = old == nil
	doc := ScriptDocument{SchemaVersion: 1, Blocks: []ScriptBlock{}, Scenes: []ScriptScene{}, Requirements: []ScriptRequirement{}, Links: []ScriptLink{}, Confirmations: []ScriptConfirmation{}, Proposals: []ScriptProposal{}}
	revision := int64(1)
	if old != nil {
		if in.BeforeTranslationDigest != ResearchMethodTranslationDigestV1(*old) {
			e = E("research_translation_stale", "原转译稿已变化，请读取完整原修订")
			return
		}
		if e = old.Text.Validate(); e != nil {
			return
		}
		if old.Text.BranchID != in.Action.BranchID || old.Text.ScriptID == w.Draft.Text.ScriptID {
			e = E("research_translation_invalid", "转译稿范围不一致")
			return
		}
		b, _ := json.Marshal(old.Text.Document)
		if e = json.Unmarshal(b, &doc); e != nil {
			return
		}
		revision = old.Text.Revision + 1
	} else if in.BeforeTranslationDigest != "" {
		e = E("research_translation_stale", "新转译稿不能声称已有修订")
		return
	}
	oldBlocks := map[string]ScriptBlock{}
	for _, b := range doc.Blocks {
		oldBlocks[b.ID] = b
	}
	retired := map[string]bool{}
	for _, id := range doc.RetiredBlockIDs {
		retired[id] = true
	}
	newBlocks := []ScriptBlock{}
	keep := map[string]bool{}
	for _, p := range in.Paragraphs {
		if retired[p.ID] {
			e = E("research_text_scope_conflict", "不能复用已移除段落身份")
			return
		}
		b, exists := oldBlocks[p.ID]
		if exists {
			if b.Kind != "raw" || b.SceneID != "" || b.SpeakerEntityID != "" {
				e = E("research_text_scope_conflict", "结构段落需在原编辑器明确修改，不能隐式转换")
				return
			}
			if b.Text != p.Text {
				out.Changes = append(out.Changes, ResearchMethodTextChangeV1{p.ID, b.Text, p.Text, "replace"})
				b.Text = p.Text
				b.ContentRevision++
			}
		} else {
			b = ScriptBlock{ID: p.ID, Kind: "raw", Text: p.Text, ContentRevision: 1}
			out.Changes = append(out.Changes, ResearchMethodTextChangeV1{p.ID, "", p.Text, "insert"})
		}
		newBlocks = append(newBlocks, b)
		keep[p.ID] = true
	}
	for _, b := range doc.Blocks {
		if !keep[b.ID] {
			out.Changes = append(out.Changes, ResearchMethodTextChangeV1{b.ID, b.Text, "", "remove"})
			doc.RetiredBlockIDs = append(doc.RetiredBlockIDs, b.ID)
		}
	}
	// The original Script command must perform an actual text/order change. A
	// mapping-only correction uses the explicit review/import route, not a fake save.
	if old != nil && reflect.DeepEqual(doc.Blocks, newBlocks) {
		e = E("research_text_no_change", "转译正文与顺序没有变化；核对或映射更正需明确原操作")
		return
	}
	doc.Blocks = newBlocks
	out.After = ResearchMethodTranslationV1{SchemaVersion: 1, Kind: in.Kind, SourceDraftDigest: in.SourceDraftDigest, Text: ResearchMethodTextPinV1{ScriptID: out.ScriptID, BranchID: in.Action.BranchID, Revision: revision, Document: doc, SHA256: ResearchMethodDocumentSHA256V1(doc)}, Mappings: []ResearchMethodTranslationMappingV1{}}
	for _, m := range in.Mappings {
		var source *ScriptBlock
		for i := range w.Draft.Text.Document.Blocks {
			b := &w.Draft.Text.Document.Blocks[i]
			if b.ID == m.SourceBlockID {
				source = b
				break
			}
		}
		if source == nil {
			e = E("research_translation_stale", "原段落不存在，不能由客户端填写来源证明")
			return
		}
		out.After.Mappings = append(out.After.Mappings, ResearchMethodTranslationMappingV1{SourceBlockID: source.ID, SourceRevision: source.ContentRevision, SourceSHA256: ScriptHash(source.Text), TargetBlockIDs: m.TargetBlockIDs, Reason: m.Reason})
	}
	if e = out.After.Validate(*w.Draft, plan.Input); e != nil {
		return
	}
	if plan.Input.ProtectedText != "" && strings.Contains(ScriptText(w.Draft.Text.Document), plan.Input.ProtectedText) && !strings.Contains(ScriptText(doc), plan.Input.ProtectedText) {
		e = E("research_protected_text_changed", "转译不能删改本次明确保护的原句")
		return
	}
	out.AfterDigest = ResearchMethodTranslationDigestV1(out.After)
	raw, _ := json.Marshal(out)
	out.Digest = ScriptHash(string(raw))
	return
}

func ApplyResearchMethodTranslationV1(w ResearchMethodWorkingStateV1, t ResearchMethodTranslationV1) ResearchMethodWorkingStateV1 {
	// Owned callers already hold/validate the actual original Script proof.
	var out ResearchMethodWorkingStateV1
	b, _ := json.Marshal(w)
	_ = json.Unmarshal(b, &out)
	oldDigest := ""
	found := false
	for i, v := range out.Translations {
		if v.Kind == t.Kind {
			oldDigest = ResearchMethodTranslationDigestV1(v)
			out.Translations[i] = t
			found = true
		}
	}
	if !found {
		out.Translations = append(out.Translations, t)
	}
	reviews := []ResearchMethodTranslationReviewV1{}
	for _, r := range out.TranslationReviews {
		if r.TranslationDigest != oldDigest {
			reviews = append(reviews, r)
		}
	}
	out.TranslationReviews = reviews
	return out
}
