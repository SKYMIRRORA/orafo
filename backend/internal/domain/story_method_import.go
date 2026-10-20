package domain

import (
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"
)

// This is immutable original media lineage, never a newly dispatched Run.
type StoryMethodImportSourceV1 struct {
	Scope         StoryMethodSourceScopeV1 `json:"scope"`
	InvocationID  string                   `json:"invocationId"`
	PlanDigest    string                   `json:"planDigest"`
	ResultID      string                   `json:"resultId"`
	CheckerDigest string                   `json:"checkerDigest"`
	SourceDigest  string                   `json:"sourceDigest"`
	Stage         string                   `json:"stage"`
	EntityID      string                   `json:"entityId"`
	RunID         string                   `json:"runId"`
	InputDigest   string                   `json:"inputDigest"`
	TakeID        string                   `json:"takeId"`
	AssetID       string                   `json:"assetId"`
	SHA256        string                   `json:"sha256"`
	MIME          string                   `json:"mimeType"`
	Size          int64                    `json:"size"`
	Width         int                      `json:"width"`
	Height        int                      `json:"height"`
}
type StoryMethodImportSelectionV1 struct {
	InvocationID string `json:"invocationId"`
	ResultID     string `json:"resultId"`
	RunID        string `json:"runId"`
	TakeID       string `json:"takeId"`
}

func (v StoryMethodImportSelectionV1) Validate() error {
	for _, id := range []string{v.InvocationID, v.ResultID, v.RunID, v.TakeID} {
		if !ValidProjectRecipeID(id) {
			return E("story_method_action_invalid", "请选择完整原计划、结果、运行和候选身份")
		}
	}
	return nil
}
func (v *StoryMethodImportSelectionV1) UnmarshalJSON(b []byte) error {
	type plain StoryMethodImportSelectionV1
	var p plain
	if e := StrictFilmJSON(b, &p, []string{"invocationId", "resultId", "runId", "takeId"}); e != nil {
		return e
	}
	*v = StoryMethodImportSelectionV1(p)
	return v.Validate()
}

type StoryMethodImportRequestV1 struct {
	Action StoryMethodActionIdentityV1  `json:"action"`
	Source StoryMethodImportSelectionV1 `json:"source"`
}

func (v StoryMethodImportRequestV1) Validate() error {
	if e := v.Action.Validate(); e != nil {
		return e
	}
	if e := v.Source.Validate(); e != nil {
		return e
	}
	if v.Action.InvocationID == v.Source.InvocationID {
		return E("story_method_action_invalid", "同计划复用仍使用原样片复用入口")
	}
	return nil
}
func (v *StoryMethodImportRequestV1) UnmarshalJSON(b []byte) error {
	type plain StoryMethodImportRequestV1
	var p plain
	if e := StrictFilmJSON(b, &p, []string{"action", "source"}); e != nil {
		return e
	}
	*v = StoryMethodImportRequestV1(p)
	return v.Validate()
}

type StoryMethodImportCheckV1 struct {
	SchemaVersion        int                         `json:"schemaVersion"`
	Kind                 string                      `json:"kind"`
	Request              StoryMethodImportRequestV1  `json:"request"`
	Candidate            StoryMethodCandidateCheckV1 `json:"candidate"`
	TargetEntityID       string                      `json:"targetEntityId"`
	TargetEntityRevision int64                       `json:"targetEntityRevision"`
	TakeRevision         int64                       `json:"takeRevision"`
	Ready                bool                        `json:"ready"`
	Digest               string                      `json:"digest"`
}
type AcceptStoryMethodImportV1 struct {
	Request               StoryMethodImportRequestV1 `json:"request"`
	ExpectedCheckerDigest string                     `json:"expectedCheckerDigest"`
	Reason                string                     `json:"reason"`
}

func (v AcceptStoryMethodImportV1) Validate() error {
	if e := v.Request.Validate(); e != nil {
		return e
	}
	if !ValidSHA256(v.ExpectedCheckerDigest) || strings.TrimSpace(v.Reason) == "" || !utf8.ValidString(v.Reason) || utf8.RuneCountInString(v.Reason) > 2000 {
		return E("story_method_action_invalid", "请核对当前检查并明确说明本次原素材是否适合当前原稿")
	}
	return nil
}
func (v *AcceptStoryMethodImportV1) UnmarshalJSON(b []byte) error {
	type plain AcceptStoryMethodImportV1
	var p plain
	if e := StrictFilmJSON(b, &p, []string{"request", "expectedCheckerDigest", "reason"}); e != nil {
		return e
	}
	*v = AcceptStoryMethodImportV1(p)
	return v.Validate()
}

type StoryMethodImportReceiptV1 struct {
	SchemaVersion    int                        `json:"schemaVersion"`
	Kind             string                     `json:"kind"`
	ActionType       string                     `json:"actionType"`
	State            string                     `json:"state"`
	Scope            StoryMethodSourceScopeV1   `json:"scope"`
	InvocationID     string                     `json:"invocationId"`
	MessageID        string                     `json:"messageId"`
	Request          *AcceptStoryMethodImportV1 `json:"request"`
	CanonicalRequest string                     `json:"canonicalRequest"`
	RequestHash      string                     `json:"requestHash"`
	Checker          *StoryMethodImportCheckV1  `json:"checker"`
	ResultID         string                     `json:"resultId"`
	RecordedAt       *time.Time                 `json:"recordedAt"`
}

func StoryMethodImportCanonical(s StoryMethodSourceScopeV1, in AcceptStoryMethodImportV1) (string, string) {
	b, _ := json.Marshal(struct {
		Scope   StoryMethodSourceScopeV1  `json:"scope"`
		Request AcceptStoryMethodImportV1 `json:"request"`
	}{s, in})
	return string(b), ScriptHash(string(b))
}

type StoryMethodImportOptionsRequestV1 struct {
	Action         StoryMethodActionIdentityV1 `json:"action"`
	BeforeResultID string                      `json:"beforeResultId"`
	Limit          int                         `json:"limit"`
}

func (v *StoryMethodImportOptionsRequestV1) UnmarshalJSON(b []byte) error {
	type plain StoryMethodImportOptionsRequestV1
	var p plain
	if e := StrictFilmJSON(b, &p, []string{"action", "beforeResultId", "limit"}); e != nil {
		return e
	}
	*v = StoryMethodImportOptionsRequestV1(p)
	return v.Validate()
}
func (v StoryMethodImportOptionsRequestV1) Validate() error {
	if e := v.Action.Validate(); e != nil {
		return e
	}
	if v.Limit < 1 || v.Limit > 50 || v.BeforeResultID != "" && !ValidProjectRecipeID(v.BeforeResultID) {
		return E("story_method_action_invalid", "请按原候选位置读取1至50项")
	}
	return nil
}

type StoryMethodImportOptionV1 struct {
	Source     StoryMethodImportSourceV1 `json:"source"`
	Title      string                    `json:"title"`
	AcceptedAt time.Time                 `json:"acceptedAt"`
}
type StoryMethodImportOptionsV1 struct {
	SchemaVersion      int                               `json:"schemaVersion"`
	Scope              StoryMethodSourceScopeV1          `json:"scope"`
	Request            StoryMethodImportOptionsRequestV1 `json:"request"`
	Items              []StoryMethodImportOptionV1       `json:"items"`
	NextBeforeResultID string                            `json:"nextBeforeResultId"`
}
