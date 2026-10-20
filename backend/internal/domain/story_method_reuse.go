package domain

import (
	"encoding/json"
	"strings"
	"time"
)

type StoryMethodReuseRequestV1 struct {
	Action   StoryMethodActionIdentityV1 `json:"action"`
	ResultID string                      `json:"resultId"`
	Reason   string                      `json:"reason"`
}

func (v StoryMethodReuseRequestV1) Validate() error {
	if e := v.Action.Validate(); e != nil {
		return e
	}
	if !ValidProjectRecipeID(v.ResultID) || strings.TrimSpace(v.Reason) == "" || len(v.Reason) > 8000 {
		return E("story_method_action_invalid", "请选择已确认样片并说明复用结论")
	}
	return nil
}
func (v *StoryMethodReuseRequestV1) UnmarshalJSON(raw []byte) error {
	type plain StoryMethodReuseRequestV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"action", "resultId", "reason"}); e != nil {
		return e
	}
	*v = StoryMethodReuseRequestV1(p)
	return v.Validate()
}

type StoryMethodReuseReceiptV1 struct {
	SchemaVersion    int                          `json:"schemaVersion"`
	Kind             string                       `json:"kind"`
	ActionType       string                       `json:"actionType"`
	State            string                       `json:"state"`
	Scope            StoryMethodSourceScopeV1     `json:"scope"`
	InvocationID     string                       `json:"invocationId"`
	MessageID        string                       `json:"messageId"`
	Request          *StoryMethodReuseRequestV1   `json:"request"`
	CanonicalRequest string                       `json:"canonicalRequest"`
	RequestHash      string                       `json:"requestHash"`
	Original         *StoryMethodCandidateCheckV1 `json:"original"`
	RecordedAt       *time.Time                   `json:"recordedAt"`
}

func StoryMethodReuseCanonical(scope StoryMethodSourceScopeV1, in StoryMethodReuseRequestV1) (string, string) {
	raw, _ := json.Marshal(struct {
		Scope   StoryMethodSourceScopeV1  `json:"scope"`
		Request StoryMethodReuseRequestV1 `json:"request"`
	}{scope, in})
	return string(raw), ScriptHash(string(raw))
}
