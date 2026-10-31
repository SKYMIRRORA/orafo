package harness

import (
	"orafo/internal/creativeteam"
	"time"
)

// The conversation is an owner-private message aggregate. Runtime Run remains
// the sole execution state machine; the browser cannot write execution facts.
type PersonalAgentBindingV1 struct {
	SchemaVersion     int                          `json:"schemaVersion"`
	LoopPolicyVersion int                          `json:"loopPolicyVersion,omitempty"`
	ConversationID    string                       `json:"conversationId"`
	MessageID         string                       `json:"messageId"`
	UseMemories       bool                         `json:"useMemories"`
	ProfileRevision   int64                        `json:"profileRevision"`
	MemoryRevisions   map[string]int64             `json:"memoryRevisions"`
	MemoryEpoch       int64                        `json:"memoryEpoch"`
	ProjectID         string                       `json:"projectId,omitempty"`
	BranchID          string                       `json:"branchId,omitempty"`
	TargetObjectID    string                       `json:"targetObjectId,omitempty"`
	TargetRevision    int64                        `json:"targetRevision,omitempty"`
	MemberPersonaID   string                       `json:"memberPersonaId,omitempty"`
	MemberDefinition  *creativeteam.RuntimeBinding `json:"memberDefinition,omitempty"`
}

type PersonalConversation struct {
	ID                   string    `json:"id"`
	Title                string    `json:"title"`
	Revision             int64     `json:"revision"`
	CreatedAt            time.Time `json:"createdAt"`
	UpdatedAt            time.Time `json:"updatedAt"`
	PersonaID            string    `json:"personaId,omitempty"`
	SourceConversationID string    `json:"sourceConversationId,omitempty"`
	ForkThroughTurnID    string    `json:"forkThroughTurnId,omitempty"`
	ForkThroughSeq       int64     `json:"forkThroughSeq,omitempty"`
	ForkSourceDigest     string    `json:"forkSourceDigest,omitempty"`
}
type PersonalConversationPage struct {
	PersonaID                  string                 `json:"personaId,omitempty"`
	MemberConversationsVersion int                    `json:"memberConversationsVersion,omitempty"`
	Query                      string                 `json:"q"`
	Conversations              []PersonalConversation `json:"conversations"`
	NextCursor                 string                 `json:"nextCursor,omitempty"`
	SnapshotExpiresAt          time.Time              `json:"snapshotExpiresAt"`
	UnavailableCount           int                    `json:"unavailableCount,omitempty"`
}
type PersonalTurnPage struct {
	Conversation      PersonalConversation `json:"conversation"`
	Turns             []PersonalTurn       `json:"turns"`
	OlderCursor       string               `json:"olderCursor,omitempty"`
	SnapshotExpiresAt time.Time            `json:"snapshotExpiresAt"`
	UnavailableCount  int                  `json:"unavailableCount,omitempty"`
}
type PersonalMessageRequest struct {
	ID             string `json:"id"`
	RunID          string `json:"runId"`
	Text           string `json:"text"`
	ProjectID      string `json:"projectId,omitempty"`
	BranchID       string `json:"branchId,omitempty"`
	TargetObjectID string `json:"targetObjectId,omitempty"`
	UseMemories    *bool  `json:"useMemories,omitempty"`
}
type PersonalTurn struct {
	ID           string             `json:"id"`
	HistoryOrder string             `json:"historyOrder,omitempty"`
	Text         string             `json:"text"`
	Run          Run                `json:"run"`
	CreatedAt    time.Time          `json:"createdAt"`
	Proposals    []PersonalProposal `json:"proposals"`
}
type PersonalProposal struct {
	TargetTitle    string              `json:"targetTitle"`
	ID             string              `json:"id"`
	Revision       int64               `json:"revision"`
	RunID          string              `json:"runId"`
	Kind           string              `json:"kind"`
	ProjectID      string              `json:"projectId"`
	BranchID       string              `json:"branchId"`
	TargetObjectID string              `json:"targetObjectId"`
	TargetRevision int64               `json:"targetRevision"`
	Prompt         string              `json:"prompt"`
	Size           string              `json:"size"`
	Model          string              `json:"model,omitempty"`
	Count          int                 `json:"count,omitempty"`
	Quote          *QuotePreviewResult `json:"quote,omitempty"`
	QuoteToken     string              `json:"quoteToken,omitempty"`
	State          string              `json:"state"`
	ChildRunID     string              `json:"childRunId"`
	DeliveryState  string              `json:"deliveryState"`
	ChildRun       *Run                `json:"childRun,omitempty"`
	ArtifactRefs   []string            `json:"artifactRefs"`
	CreatedAt      time.Time           `json:"createdAt"`
}

func personalError(code, message string) error { return &RuntimeError{code, message} }
