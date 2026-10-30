package harness

import "time"

// A browser selects a private transcript; it cannot construct execution scope.
type NodeConversationSelection struct {
	automatic    bool
	ThreadID     string `json:"threadId"`
	BaseHead     string `json:"baseHead"`
	Instruction  string `json:"instruction"`
	CreativeMode string `json:"creativeMode"`
	Section      string `json:"section,omitempty"`
	Task         string `json:"task,omitempty"`
}

type CreateNodeConversationRequest struct {
	ID             string `json:"id"`
	ProjectID      string `json:"projectId"`
	BranchID       string `json:"branchId"`
	TargetObjectID string `json:"targetObjectId"`
}
type NodeConversationNoticeRequest struct {
	ID           string                 `json:"id"`
	BaseHead     string                 `json:"baseHead"`
	Instruction  string                 `json:"instruction"`
	CreativeMode string                 `json:"creativeMode"`
	Section      string                 `json:"section,omitempty"`
	Task         string                 `json:"task,omitempty"`
	Notice       NodeConversationNotice `json:"notice"`
}
type NodeConversationLegacyRequest struct {
	ProjectID              string `json:"projectId"`
	BranchID               string `json:"branchId"`
	TargetObjectID         string `json:"targetObjectId"`
	SourceEntityID         string `json:"sourceEntityId"`
	ExpectedSourceRevision int64  `json:"expectedSourceRevision"`
	LegacyTopicID          string `json:"legacyTopicId"`
}

type NodeConversationBinding struct {
	ThreadID          string `json:"threadId"`
	TurnID            string `json:"turnId"`
	HistoryOrder      string `json:"historyOrder,omitempty"`
	BaseHead          string `json:"baseHead"`
	Instruction       string `json:"instruction"`
	InstructionSource string `json:"instructionSource"`
	CreativeMode      string `json:"creativeMode"`
	Section           string `json:"section,omitempty"`
	Task              string `json:"task,omitempty"`
	Automatic         bool   `json:"automatic,omitempty"`
}

type NodeConversation struct {
	ID               string    `json:"id"`
	WorkspaceID      string    `json:"workspaceId"`
	ProjectID        string    `json:"projectId"`
	BranchID         string    `json:"branchId"`
	TargetObjectID   string    `json:"targetObjectId"`
	TargetTitle      string    `json:"targetTitle"`
	TargetKind       string    `json:"targetKind"`
	Title            string    `json:"title"`
	HeadOrder        string    `json:"headOrder"`
	Archived         bool      `json:"archived"`
	MetadataRevision string    `json:"metadataRevision"`
	Revision         int64     `json:"revision"`
	Deleted              bool      `json:"deleted"`
	SourceConversationID string    `json:"sourceConversationId,omitempty"`
	ForkThroughTurnID    string    `json:"forkThroughTurnId,omitempty"`
	ForkThroughSeq       int64     `json:"forkThroughSeq,omitempty"`
	ForkSourceDigest     string    `json:"forkSourceDigest,omitempty"`
	ForkRequestID        string    `json:"forkRequestId,omitempty"`
	SourceAvailable      bool      `json:"sourceAvailable"`
	ReadOnly         bool      `json:"readOnly"`
	Coverage         string    `json:"coverage"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

type NodeConversationNotice struct {
	Kind   string   `json:"kind"`
	Text   string   `json:"text"`
	Issues []string `json:"issues"`
}
type NodeConversationLegacy struct {
	Messages       []CanvasConversationTurnV1 `json:"messages"`
	Author         string                     `json:"author"`
	SourceEntityID string                     `json:"sourceEntityId"`
	SourceRevision int64                      `json:"sourceRevision"`
	LegacyTopicID  string                     `json:"legacyTopicId"`
}
type NodeConversationTurn struct {
	ID                string                  `json:"id"`
	ConversationID    string                  `json:"conversationId"`
	HistoryOrder      string                  `json:"historyOrder"`
	Kind              string                  `json:"kind"`
	Instruction       string                  `json:"instruction"`
	InstructionSource string                  `json:"instructionSource"`
	CreativeMode      string                  `json:"creativeMode,omitempty"`
	Section           string                  `json:"section,omitempty"`
	Task              string                  `json:"task,omitempty"`
	CreatedAt         time.Time               `json:"createdAt"`
	RunID             string                  `json:"runId,omitempty"`
	Run               *Run                    `json:"run,omitempty"`
	Notice            *NodeConversationNotice `json:"notice,omitempty"`
	Legacy            *NodeConversationLegacy `json:"legacy,omitempty"`
}
type NodeConversationPage struct {
	Query             string             `json:"q"`
	Archived          bool               `json:"archived"`
	Conversations     []NodeConversation `json:"conversations"`
	NextCursor        string             `json:"nextCursor,omitempty"`
	SnapshotExpiresAt time.Time          `json:"snapshotExpiresAt"`
}
type NodeConversationDetail struct {
	Conversation      NodeConversation       `json:"conversation"`
	Turns             []NodeConversationTurn `json:"turns"`
	OlderCursor       string                 `json:"olderCursor,omitempty"`
	SnapshotExpiresAt time.Time              `json:"snapshotExpiresAt"`
}
type nodeConversationResult struct {
	Conversation    NodeConversation      `json:"conversation"`
	Turn            *NodeConversationTurn `json:"turn,omitempty"`
	AlreadyImported bool                  `json:"alreadyImported,omitempty"`
}
