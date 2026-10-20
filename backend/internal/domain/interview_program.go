package domain

import "encoding/json"

// The request contains only frozen source/editorial data, never a client graph.
type InterviewProgramRequestV1 struct {
	SchemaVersion int                       `json:"schemaVersion"`
	InvocationID  string                    `json:"invocationId"`
	Input         InterviewMethodInputV1    `json:"input"`
	Source        InterviewMethodSourceV1   `json:"source"`
	Proposal      InterviewMethodProposalV1 `json:"proposal"`
}
type InterviewPayloadV1 struct {
	Request    InterviewProgramRequestV1 `json:"request"`
	PlanDigest string                    `json:"planDigest,omitempty"`
}
type InterviewCheckLinkV1 struct {
	DiagnosticID  string `json:"diagnosticId"`
	ReviewCheckID string `json:"reviewCheckId"`
}
type InterviewSequencePlanV1 struct {
	Key        string                 `json:"key"`
	BranchID   string                 `json:"branchId"`
	TimelineID string                 `json:"timelineId"`
	Paper      PaperEditPlan          `json:"paper"`
	CheckLinks []InterviewCheckLinkV1 `json:"checkLinks"`
}
type InterviewPlanV1 struct {
	SchemaVersion      int                       `json:"schemaVersion"`
	Kind               string                    `json:"kind"`
	Command            Command                   `json:"command"`
	ProgramBranchID    string                    `json:"programBranchId"`
	ProgramTimelineID  string                    `json:"programTimelineId"`
	Paper              PaperEditPlan             `json:"paper"`
	CheckLinks         []InterviewCheckLinkV1    `json:"checkLinks"`
	Excerpts           []InterviewSequencePlanV1 `json:"excerpts"`
	Changes            []Change                  `json:"changes"`
	RequiredEditLeases []LeaseResource           `json:"requiredEditLeases"`
	Digest             string                    `json:"digest"`
}

func CompileInterviewMethodDocumentV1(invocation string, in InterviewMethodInputV1, p InterviewMethodProposalV1, s InterviewMethodSourceV1) (InterviewProgramRequestV1, error) {
	out := InterviewProgramRequestV1{1, invocation, in, s, p}
	if !ValidProjectRecipeID(invocation) {
		return out, E("interview_method_invalid", "原方法身份无效")
	}
	if e := ValidateInterviewProposalSourceV1(in, s, p); e != nil {
		return out, e
	}
	return out, nil
}
func (v *InterviewProgramRequestV1) UnmarshalJSON(b []byte) error {
	type p InterviewProgramRequestV1
	return StrictFilmJSON(b, (*p)(v), []string{"schemaVersion", "invocationId", "input", "source", "proposal"})
}
func (v *InterviewPlanV1) UnmarshalJSON(b []byte) error {
	type p InterviewPlanV1
	return StrictFilmJSON(b, (*p)(v), []string{"schemaVersion", "kind", "command", "programBranchId", "programTimelineId", "paper", "checkLinks", "excerpts", "changes", "requiredEditLeases", "digest"})
}
func (v *InterviewSequencePlanV1) UnmarshalJSON(b []byte) error {
	type p InterviewSequencePlanV1
	return StrictFilmJSON(b, (*p)(v), []string{"key", "branchId", "timelineId", "paper", "checkLinks"})
}
func (v *InterviewCheckLinkV1) UnmarshalJSON(b []byte) error {
	type p InterviewCheckLinkV1
	return StrictFilmJSON(b, (*p)(v), []string{"diagnosticId", "reviewCheckId"})
}
func (v *InterviewPayloadV1) UnmarshalJSON(b []byte) error {
	type p InterviewPayloadV1
	return StrictFilmJSON(b, (*p)(v), []string{"request"})
}
func DecodeInterviewPayload(b []byte) (InterviewPayloadV1, error) {
	var v InterviewPayloadV1
	e := json.Unmarshal(b, &v)
	if e != nil {
		return v, e
	}
	if v.Request.SchemaVersion != 1 {
		return v, E("interview_method_invalid", "独立节目写入版本无效")
	}
	_, e = CompileInterviewMethodDocumentV1(v.Request.InvocationID, v.Request.Input, v.Request.Proposal, v.Request.Source)
	return v, e
}
func CanonicalInterviewPayload(b []byte) (json.RawMessage, error) {
	v, e := DecodeInterviewPayload(b)
	if e != nil {
		return nil, e
	}
	return json.Marshal(v)
}
