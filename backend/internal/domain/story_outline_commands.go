package domain

import (
	"bytes"
	"encoding/json"
)

const StoryOutlineApply = "script.outline.apply"
const StoryOutlineUndo = "script.outline.undo"

// The existing HTTP command envelope is capped at 2 MiB. Reserve 256 KiB for
// scope/revisions and transport metadata; the inner compiler plan stays 1.5 MiB.
const StoryOutlineMaxPayloadBytes = 1792 * 1024

func storyCommandObject(raw []byte, out any, required []string, maxBytes int) error {
	if len(raw) > maxBytes {
		return storyError("body", "起稿提交超过本批大小限制，请缩短场镜正文并重新预览")
	}
	if e := DecodeTextRevisionObjectStrict(raw, out, required, nil); e != nil {
		return storyError("body", "起稿 JSON 缺少字段、含未知字段、重复字段或无效文字")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(out); e != nil {
		return storyError("body", "起稿 JSON 含未知字段或错误类型")
	}
	return nil
}

func ValidateStoryOutlineApplySize(request StoryOutlineRequest, plan StoryOutlinePlan) error {
	raw, e := json.Marshal(StoryOutlineApplyPayload{Request: request, Plan: plan})
	if e != nil {
		return e
	}
	if len(raw) > StoryOutlineMaxPayloadBytes {
		return storyError("body", "完整起稿提交过大，请缩短场镜正文并重新预览")
	}
	return nil
}
func ValidateStoryOutlineUndoSize(plan StoryOutlineUndoPlan) error {
	raw, e := json.Marshal(struct {
		Plan StoryOutlineUndoPlan `json:"plan"`
	}{plan})
	if e != nil {
		return e
	}
	if len(raw) > StoryOutlineMaxPayloadBytes {
		return storyError("body", "完整撤销组超出本批范围，原稿保持不变")
	}
	return nil
}

type StoryOutlineProposalRef struct {
	RunID      string `json:"runId"`
	ProposalID string `json:"proposalId"`
}
type StoryOutlineRequest struct {
	SchemaVersion int                     `json:"schemaVersion"`
	CommandID     string                  `json:"commandId"`
	BranchID      string                  `json:"branchId"`
	Proposal      StoryOutlineProposalRef `json:"proposal"`
	Draft         StoryOutlineDraft       `json:"draft"`
}
type StoryOutlinePreview struct {
	Plan              StoryOutlinePlan `json:"plan"`
	CommandScope      Scope            `json:"commandScope"`
	ExpectedRevisions map[string]int64 `json:"expectedRevisions"`
}
type StoryOutlineApplyPayload struct {
	Request StoryOutlineRequest `json:"request"`
	Plan    StoryOutlinePlan    `json:"plan"`
}
type StoryOutlineUndoRequest struct {
	SchemaVersion     int    `json:"schemaVersion"`
	CommandID         string `json:"commandId"`
	BranchID          string `json:"branchId"`
	OriginalCommandID string `json:"originalCommandId"`
}
type StoryOutlineUndoPlan struct {
	Kind                string                  `json:"kind"`
	SchemaVersion       int                     `json:"schemaVersion"`
	CompilerVersion     string                  `json:"compilerVersion"`
	Scope               StoryOutlineScope       `json:"scope"`
	Request             StoryOutlineUndoRequest `json:"request"`
	OriginalPlanDigest  string                  `json:"originalPlanDigest"`
	OriginalRequestHash string                  `json:"originalRequestHash"`
	Changes             []Change                `json:"changes"`
	CommandScope        Scope                   `json:"commandScope"`
	ExpectedRevisions   map[string]int64        `json:"expectedRevisions"`
	Digest              string                  `json:"digest"`
}
type StoryOutlineUndoPreview struct {
	Plan              StoryOutlineUndoPlan `json:"plan"`
	CommandScope      Scope                `json:"commandScope"`
	ExpectedRevisions map[string]int64     `json:"expectedRevisions"`
}

func (v *StoryOutlineProposalRef) UnmarshalJSON(b []byte) error {
	type plain StoryOutlineProposalRef
	return storyObject(b, (*plain)(v), []string{"runId", "proposalId"})
}
func (v *StoryOutlineRequest) UnmarshalJSON(b []byte) error {
	type plain StoryOutlineRequest
	return storyObject(b, (*plain)(v), []string{"schemaVersion", "commandId", "branchId", "proposal", "draft"})
}
func (v *StoryOutlineUndoRequest) UnmarshalJSON(b []byte) error {
	type plain StoryOutlineUndoRequest
	return storyObject(b, (*plain)(v), []string{"schemaVersion", "commandId", "branchId", "originalCommandId"})
}
func (v *StoryOutlineUndoPlan) UnmarshalJSON(b []byte) error {
	type plain StoryOutlineUndoPlan
	return storyCommandObject(b, (*plain)(v), []string{"kind", "schemaVersion", "compilerVersion", "scope", "request", "originalPlanDigest", "originalRequestHash", "changes", "commandScope", "expectedRevisions", "digest"}, StoryOutlineMaxPayloadBytes)
}
func DecodeStoryOutlineApplyPayload(raw []byte) (StoryOutlineApplyPayload, error) {
	var out StoryOutlineApplyPayload
	var wire struct {
		Request StoryOutlineRequest `json:"request"`
		Plan    json.RawMessage     `json:"plan"`
	}
	if e := storyCommandObject(raw, &wire, []string{"request", "plan"}, StoryOutlineMaxPayloadBytes); e != nil {
		return out, e
	}
	plan, e := DecodeStoryOutlinePlan(wire.Plan)
	out.Request = wire.Request
	out.Plan = plan
	return out, e
}
func DecodeStoryOutlineUndoPayload(raw []byte) (StoryOutlineUndoPlan, error) {
	var out struct {
		Plan StoryOutlineUndoPlan `json:"plan"`
	}
	e := storyCommandObject(raw, &out, []string{"plan"}, StoryOutlineMaxPayloadBytes)
	return out.Plan, e
}
func CanonicalStoryOutlinePayload(kind string, raw []byte) (json.RawMessage, error) {
	if kind == StoryOutlineApply {
		p, e := DecodeStoryOutlineApplyPayload(raw)
		if e != nil {
			return nil, e
		}
		return json.Marshal(p)
	}
	if kind == StoryOutlineUndo {
		p, e := DecodeStoryOutlineUndoPayload(raw)
		if e != nil {
			return nil, e
		}
		return json.Marshal(struct {
			Plan StoryOutlineUndoPlan `json:"plan"`
		}{p})
	}
	return nil, E("invalid_argument", "不支持的起稿命令")
}
func ValidateStoryOutlineRequest(r StoryOutlineRequest) error {
	for _, id := range []string{r.CommandID, r.BranchID, r.Proposal.RunID, r.Proposal.ProposalID} {
		if !ValidProjectRecipeID(id) {
			return E("invalid_argument", "起稿身份必须为规范 UUID")
		}
	}
	if r.SchemaVersion != 1 {
		return E("invalid_argument", "仅支持起稿请求版本 1")
	}
	return nil
}
