package domain

import (
	"strings"
	"time"
	"unicode/utf8"
)

type StoryMethodReopenRequestV1 struct {
	Action StoryMethodActionIdentityV1 `json:"action"`
	Reason string                      `json:"reason"`
}

func (v StoryMethodReopenRequestV1) Validate() error {
	if e := v.Action.Validate(); e != nil {
		return e
	}
	if strings.TrimSpace(v.Reason) == "" || len(v.Reason) > 8000 || !utf8.ValidString(v.Reason) {
		return E("story_method_action_invalid", "请说明返回结构补充的原因")
	}
	return nil
}
func (v *StoryMethodReopenRequestV1) UnmarshalJSON(raw []byte) error {
	type plain StoryMethodReopenRequestV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"action", "reason"}); e != nil {
		return e
	}
	*v = StoryMethodReopenRequestV1(p)
	return v.Validate()
}

type StoryMethodReopenGroupV1 struct {
	ID          string `json:"id"`
	Key         string `json:"key"`
	Revision    int64  `json:"revision"`
	BeforeState string `json:"beforeState"`
	AfterState  string `json:"afterState"`
}
type StoryMethodReopenPlanV1 struct {
	SchemaVersion             int                        `json:"schemaVersion"`
	Kind                      string                     `json:"kind"`
	Scope                     StoryMethodSourceScopeV1   `json:"scope"`
	Request                   StoryMethodReopenRequestV1 `json:"request"`
	SourceDigest              string                     `json:"sourceDigest"`
	ScriptDocumentID          string                     `json:"scriptDocumentId"`
	ScriptRevision            int64                      `json:"scriptRevision"`
	OriginalStructureResultID string                     `json:"originalStructureResultId"`
	FromGeneration            int                        `json:"fromGeneration"`
	ToGeneration              int                        `json:"toGeneration"`
	Groups                    []StoryMethodReopenGroupV1 `json:"groups"`
	LocalOperationsBefore     int                        `json:"localOperationsBefore"`
	LocalOperationsAfter      int                        `json:"localOperationsAfter"`
	MaxLocalOperations        int                        `json:"maxLocalOperations"`
	Digest                    string                     `json:"digest"`
}
type ExecuteStoryMethodReopenV1 struct {
	Plan StoryMethodReopenPlanV1 `json:"plan"`
}
type StoryMethodReopenReceiptV1 struct {
	SchemaVersion    int                      `json:"schemaVersion"`
	Kind             string                   `json:"kind"`
	ActionType       string                   `json:"actionType"`
	State            string                   `json:"state"`
	Scope            StoryMethodSourceScopeV1 `json:"scope"`
	MessageID        string                   `json:"messageId"`
	InvocationID     string                   `json:"invocationId"`
	Request          *StoryMethodReopenPlanV1 `json:"request"`
	CanonicalRequest string                   `json:"canonicalRequest"`
	RequestHash      string                   `json:"requestHash"`
	RecordedAt       *time.Time               `json:"recordedAt"`
}
