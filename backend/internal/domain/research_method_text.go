package domain

import (
	"encoding/json"
	"reflect"
	"strings"
)

type ResearchMethodParagraphV1 struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}
type ResearchMethodSectionRequestV1 struct {
	Action            ResearchMethodActionV1      `json:"action"`
	SectionID         string                      `json:"sectionId"`
	BeforeDraftDigest string                      `json:"beforeDraftDigest"`
	Paragraphs        []ResearchMethodParagraphV1 `json:"paragraphs"`
	Confirmed         bool                        `json:"confirmed"`
	Reason            string                      `json:"reason"`
}

func (v ResearchMethodSectionRequestV1) Validate() error {
	if e := v.Action.Validate(); e != nil {
		return e
	}
	if !ValidProjectRecipeID(v.SectionID) || v.BeforeDraftDigest != "" && !ValidSHA256(v.BeforeDraftDigest) || len(v.Paragraphs) < 1 || len(v.Paragraphs) > 100 || !v.Confirmed || !researchText(v.Reason, 4000, false) {
		return E("research_text_invalid", "请明确当前章节、原稿和完整段落，并人工确认本次保存")
	}
	seen := map[string]bool{}
	size := 0
	for _, p := range v.Paragraphs {
		if !ValidProjectRecipeID(p.ID) || seen[p.ID] || !researchText(p.Text, ScriptFileMaxBytes, false) {
			return E("research_text_invalid", "段落身份不能重复，正文需非空完整原文")
		}
		seen[p.ID] = true
		size += len(p.Text)
	}
	if size > ScriptFileMaxBytes {
		return E("research_text_too_large", "本次章节超过文本原件上限，未截断")
	}
	return nil
}
func (v *ResearchMethodSectionRequestV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodSectionRequestV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"action", "sectionId", "beforeDraftDigest", "paragraphs", "confirmed", "reason"}, nil)
}
func (v *ResearchMethodParagraphV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodParagraphV1
	return DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"id", "text"}, nil)
}

type ResearchMethodTextChangeV1 struct {
	BlockID string `json:"blockId"`
	Before  string `json:"before"`
	After   string `json:"after"`
	Kind    string `json:"kind"`
}
type ResearchMethodSectionPlanV1 struct {
	SchemaVersion       int                            `json:"schemaVersion"`
	Request             ResearchMethodSectionRequestV1 `json:"request"`
	EntityID            string                         `json:"entityId"`
	ScriptID            string                         `json:"scriptId"`
	Create              bool                           `json:"create"`
	BeforeDigest        string                         `json:"beforeDigest"`
	After               ResearchMethodDraftV1          `json:"after"`
	AfterDigest         string                         `json:"afterDigest"`
	Changes             []ResearchMethodTextChangeV1   `json:"changes"`
	ExpiredClaimIDs     []string                       `json:"expiredClaimIds"`
	RemainingSectionIDs []string                       `json:"remainingSectionIds"`
	LocalOperations     int                            `json:"localOperations"`
	Digest              string                         `json:"digest"`
}

func (v *ResearchMethodSectionPlanV1) UnmarshalJSON(raw []byte) error {
	type plain ResearchMethodSectionPlanV1
	return DecodeTextRevisionObjectStrict(raw, (*plain)(v), []string{"schemaVersion", "request", "entityId", "scriptId", "create", "beforeDigest", "after", "afterDigest", "changes", "expiredClaimIds", "remainingSectionIds", "localOperations", "digest"}, nil)
}
func (v *ResearchMethodTextChangeV1) UnmarshalJSON(raw []byte) error {
	type plain ResearchMethodTextChangeV1
	return DecodeTextRevisionObjectStrict(raw, (*plain)(v), []string{"blockId", "before", "after", "kind"}, nil)
}

// This compiles exactly one author's section. Other sections retain block IDs,
// text and content revisions; no model or client can replace the whole article.
// Runtime must resolve the actual original Script row before and after command.
func CompileResearchMethodSectionV1(plan ResearchMethodInitialPlanV1, working ResearchMethodWorkingStateV1, in ResearchMethodSectionRequestV1) (ResearchMethodSectionPlanV1, error) {
	a := in.Action
	scriptID := ResearchMethodDerivedID(a.InvocationID, "script", "article/"+a.MessageID)
	if working.Draft != nil {
		scriptID = working.Draft.Text.ScriptID
	}
	out := ResearchMethodSectionPlanV1{SchemaVersion: 1, Request: in, EntityID: ResearchMethodDerivedID(scriptID, "entity", "article"), ScriptID: scriptID, BeforeDigest: in.BeforeDraftDigest, Changes: []ResearchMethodTextChangeV1{}, ExpiredClaimIDs: []string{}, RemainingSectionIDs: []string{}, LocalOperations: 1}
	if e := in.Validate(); e != nil {
		return out, e
	}
	if e := working.Validate(plan); e != nil {
		return out, e
	}
	if a.SourcesDigest != plan.SourcesDigest || working.Outline == nil || working.OutlineReview == nil {
		return out, E("research_human_review_required", "请先核对当前资料、论断与大纲")
	}
	found := false
	for _, s := range working.Outline.Sections {
		if s.ID == in.SectionID {
			found = true
		}
	}
	if !found {
		return out, E("research_text_invalid", "本次章节不属于已确认大纲")
	}
	var before ResearchMethodDraftV1
	out.Create = working.Draft == nil
	if out.Create {
		if in.BeforeDraftDigest != "" {
			return out, E("research_draft_stale", "新稿不能声称已有原修订")
		}
		before = ResearchMethodDraftV1{SchemaVersion: 1, OutlineDigest: ResearchMethodOutlineDigestV1(*working.Outline), Text: ResearchMethodTextPinV1{ScriptID: out.ScriptID, BranchID: a.BranchID, Revision: 0, Document: ScriptDocument{SchemaVersion: 1, Blocks: []ScriptBlock{}, Scenes: []ScriptScene{}, Requirements: []ScriptRequirement{}, Links: []ScriptLink{}, Confirmations: []ScriptConfirmation{}, Proposals: []ScriptProposal{}}}, Sections: []ResearchMethodSectionBlocksV1{}, Claims: []ResearchMethodClaimPlacementV1{}, OmittedClaims: []ResearchMethodClaimOmissionV1{}}
	} else {
		before = *working.Draft
		if in.BeforeDraftDigest != ResearchMethodDraftDigestV1(before) || before.Text.ScriptID != out.ScriptID || before.Text.BranchID != a.BranchID {
			return out, E("research_draft_stale", "原保存稿修订或范围已变化")
		}
		if e := before.Text.Validate(); e != nil {
			return out, e
		}
		if before.OutlineDigest != ResearchMethodOutlineDigestV1(*working.Outline) {
			return out, E("research_outline_changed", "正文仍绑定旧大纲，请先明确预览导入和章节映射，不能静默重排")
		}
	}
	raw, _ := json.Marshal(before)
	if e := json.Unmarshal(raw, &out.After); e != nil {
		return out, e
	}
	oldBlocks := map[string]ScriptBlock{}
	for _, b := range before.Text.Document.Blocks {
		oldBlocks[b.ID] = b
	}
	sectionBlocks := map[string][]string{}
	ownership := map[string]string{}
	knownSections := map[string]bool{}
	for _, s := range working.Outline.Sections {
		knownSections[s.ID] = true
	}
	for _, s := range before.Sections {
		if !knownSections[s.SectionID] || sectionBlocks[s.SectionID] != nil || len(s.BlockIDs) == 0 {
			return out, E("research_record_unverifiable", "原章节归属无法核对")
		}
		sectionBlocks[s.SectionID] = s.BlockIDs
		for _, id := range s.BlockIDs {
			if ownership[id] != "" {
				return out, E("research_record_unverifiable", "原稿段落重复归属")
			}
			if _, ok := oldBlocks[id]; !ok {
				return out, E("research_record_unverifiable", "原稿章节引用了缺失段落")
			}
			ownership[id] = s.SectionID
		}
	}
	if len(ownership) != len(oldBlocks) {
		return out, E("research_record_unverifiable", "原稿仍有未归属段落")
	}
	retired := map[string]bool{}
	for _, id := range before.Text.Document.RetiredBlockIDs {
		retired[id] = true
	}
	newIDs := []string{}
	nextBlocks := map[string]ScriptBlock{}
	changed := map[string]bool{}
	for _, p := range in.Paragraphs {
		if retired[p.ID] || ownership[p.ID] != "" && ownership[p.ID] != in.SectionID {
			return out, E("research_text_scope_conflict", "本次不能借用其他章节或已删除段落身份")
		}
		b := ScriptBlock{ID: p.ID, Kind: "raw", Text: p.Text, ContentRevision: 1}
		old, exists := oldBlocks[p.ID]
		if exists {
			if old.Kind != "raw" || old.SceneID != "" || old.SpeakerEntityID != "" {
				return out, E("research_text_scope_conflict", "此结构块应在原文稿编辑器明确修改，不能当普通段落覆盖")
			}
			b = old
			b.Text = p.Text
			if old.Text != p.Text {
				b.ContentRevision++
				changed[p.ID] = true
				out.Changes = append(out.Changes, ResearchMethodTextChangeV1{p.ID, old.Text, p.Text, "replace"})
			}
		} else {
			changed[p.ID] = true
			out.Changes = append(out.Changes, ResearchMethodTextChangeV1{p.ID, "", p.Text, "insert"})
		}
		newIDs = append(newIDs, p.ID)
		nextBlocks[p.ID] = b
	}
	for _, id := range sectionBlocks[in.SectionID] {
		if _, keep := nextBlocks[id]; !keep {
			changed[id] = true
			out.Changes = append(out.Changes, ResearchMethodTextChangeV1{id, oldBlocks[id].Text, "", "remove"})
			out.After.Text.Document.RetiredBlockIDs = append(out.After.Text.Document.RetiredBlockIDs, id)
		}
	}
	if len(out.Changes) == 0 && reflect.DeepEqual(sectionBlocks[in.SectionID], newIDs) {
		return out, E("research_text_no_change", "章节正文与顺序没有改变")
	}
	sectionBlocks[in.SectionID] = newIDs
	out.After.Sections = []ResearchMethodSectionBlocksV1{}
	out.After.Text.Document.Blocks = []ScriptBlock{}
	for _, section := range working.Outline.Sections {
		ids := sectionBlocks[section.ID]
		if len(ids) == 0 {
			out.RemainingSectionIDs = append(out.RemainingSectionIDs, section.ID)
			continue
		}
		out.After.Sections = append(out.After.Sections, ResearchMethodSectionBlocksV1{SectionID: section.ID, BlockIDs: ids})
		for _, id := range ids {
			b := oldBlocks[id]
			if section.ID == in.SectionID {
				b = nextBlocks[id]
			}
			out.After.Text.Document.Blocks = append(out.After.Text.Document.Blocks, b)
		}
	}
	out.After.Text.Revision++
	out.After.Text.SHA256 = ResearchMethodDocumentSHA256V1(out.After.Text.Document)
	if e := out.After.Text.Validate(); e != nil {
		return out, e
	}
	if plan.Input.ProtectedText != "" && strings.Contains(ScriptText(before.Text.Document), plan.Input.ProtectedText) && !strings.Contains(ScriptText(out.After.Text.Document), plan.Input.ProtectedText) {
		return out, E("research_protected_text_changed", "本次修改会删改明确保护的原句，未覆盖原稿")
	}
	out.After.Claims = []ResearchMethodClaimPlacementV1{}
	expired := map[string]bool{}
	for _, p := range before.Claims {
		if changed[p.Anchor.BlockID] {
			if !expired[p.ClaimID] {
				expired[p.ClaimID] = true
				out.ExpiredClaimIDs = append(out.ExpiredClaimIDs, p.ClaimID)
			}
			continue
		}
		p.Anchor.ScriptRevision = out.After.Text.Revision
		out.After.Claims = append(out.After.Claims, p)
	}
	out.AfterDigest = ResearchMethodDraftDigestV1(out.After)
	b, _ := json.Marshal(out)
	out.Digest = ScriptHash(string(b))
	return out, nil
}
