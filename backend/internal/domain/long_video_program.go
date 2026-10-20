package domain

import "encoding/json"

type LongVideoRequestV1 struct {
	SchemaVersion int                       `json:"schemaVersion"`
	InvocationID  string                    `json:"invocationId"`
	Input         LongVideoMethodInputV1    `json:"input"`
	Source        LongVideoMethodSourceV1   `json:"source"`
	Proposal      LongVideoMethodProposalV1 `json:"proposal"`
}
type LongVideoPayloadV1 struct {
	Request    LongVideoRequestV1 `json:"request"`
	PlanDigest string             `json:"planDigest"`
}
type LongVideoOutputV1 struct {
	ShortKey         string   `json:"shortKey"`
	Format           string   `json:"format"`
	Title            string   `json:"title"`
	BranchID         string   `json:"branchId"`
	TimelineID       string   `json:"timelineId"`
	EntityID         string   `json:"entityId"`
	TakeID           string   `json:"takeId"`
	TranscriptID     string   `json:"transcriptId"`
	PaperEditID      string   `json:"paperEditId"`
	UsageIDs         []string `json:"usageIds"`
	CaptionIDs       []string `json:"captionIds"`
	DurationTick     int64    `json:"durationTick"`
	CoverSourceTick  int64    `json:"coverSourceTick"`
	CoverTitle       string   `json:"coverTitle"`
	BRollSuggestions []string `json:"bRollSuggestions"`
}
type LongVideoPlanV1 struct {
	SchemaVersion      int                 `json:"schemaVersion"`
	Kind               string              `json:"kind"`
	Command            Command             `json:"command"`
	Changes            []Change            `json:"changes"`
	Outputs            []LongVideoOutputV1 `json:"outputs"`
	RequiredEditLeases []LeaseResource     `json:"requiredEditLeases"`
	Digest             string              `json:"digest"`
}

func CompileLongVideoMethodDocumentV1(invocation string, in LongVideoMethodInputV1, source LongVideoMethodSourceV1, p LongVideoMethodProposalV1) (LongVideoRequestV1, error) {
	out := LongVideoRequestV1{SchemaVersion: 1, InvocationID: invocation, Input: in, Source: source, Proposal: p}
	if !ValidID(invocation) {
		return out, E("long_video_method_invalid", "原方法身份无效")
	}
	return out, ValidateLongVideoMethodDraftV1(in, source, p)
}
func DecodeLongVideoPayload(b []byte) (LongVideoPayloadV1, error) {
	var out LongVideoPayloadV1
	e := json.Unmarshal(b, &out)
	if e == nil && (out.Request.SchemaVersion != 1 || !ValidID(out.Request.InvocationID)) {
		e = E("long_video_method_invalid", "短片命令原请求无效")
	}
	return out, e
}
func CanonicalLongVideoPayload(b []byte) (json.RawMessage, error) {
	v, e := DecodeLongVideoPayload(b)
	if e != nil {
		return nil, e
	}
	return json.Marshal(v)
}
func (v *LongVideoRequestV1) UnmarshalJSON(b []byte) error {
	type p LongVideoRequestV1
	return StrictFilmJSON(b, (*p)(v), []string{"schemaVersion", "invocationId", "input", "source", "proposal"})
}
func (v *LongVideoPayloadV1) UnmarshalJSON(b []byte) error {
	type p LongVideoPayloadV1
	return StrictFilmJSON(b, (*p)(v), []string{"request", "planDigest"})
}
