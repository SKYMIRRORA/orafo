package domain

import "time"

type StoryMethodStructureCheckV1 struct {
	SchemaVersion    int                         `json:"schemaVersion"`
	Kind             string                      `json:"kind"`
	Action           StoryMethodActionIdentityV1 `json:"action"`
	Scope            StoryMethodSourceScopeV1    `json:"scope"`
	SourceDigest     string                      `json:"sourceDigest"`
	ScriptDocumentID string                      `json:"scriptDocumentId"`
	ScriptRevision   int64                       `json:"scriptRevision"`
	OrderedShotIDs   []string                    `json:"orderedShotIds"`
	RequirementIDs   []string                    `json:"requirementIds"`
	Blockers         []StoryMethodSourceIssueV1  `json:"blockers"`
	Ready            bool                        `json:"ready"`
	Digest           string                      `json:"digest"`
}
type StoryMethodStageReviewV1 struct {
	Action        StoryMethodActionIdentityV1 `json:"action"`
	CheckerDigest string                      `json:"checkerDigest"`
	Reason        string                      `json:"reason"`
}
type StoryMethodStageReviewReceiptV1 struct {
	SchemaVersion    int                          `json:"schemaVersion"`
	Kind             string                       `json:"kind"`
	ActionType       string                       `json:"actionType"`
	State            string                       `json:"state"`
	Scope            StoryMethodSourceScopeV1     `json:"scope"`
	MessageID        string                       `json:"messageId"`
	InvocationID     string                       `json:"invocationId"`
	Request          *StoryMethodStageReviewV1    `json:"request"`
	CanonicalRequest string                       `json:"canonicalRequest"`
	RequestHash      string                       `json:"requestHash"`
	Check            *StoryMethodStructureCheckV1 `json:"check"`
	ResultID         string                       `json:"resultId"`
	Code             string                       `json:"code"`
	Message          string                       `json:"message"`
	RecordedAt       *time.Time                   `json:"recordedAt"`
}
