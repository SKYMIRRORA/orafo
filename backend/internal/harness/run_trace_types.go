package harness

import "time"

// RunTraceV1 contains navigation evidence only. It deliberately cannot contain
// conversation text, prompts, provider requests, storage paths or media URLs.
type RunTraceV1 struct {
	SchemaVersion    int                   `json:"schemaVersion"`
	Identity         RunTraceIdentity      `json:"identity"`
	Run              RunTraceRun           `json:"run"`
	Source           RunTraceSource        `json:"source"`
	NodeConversation *RunTraceConversation `json:"nodeConversation,omitempty"`
	Production       *RunTraceProduction   `json:"production,omitempty"`
	Outputs          []RunTraceOutput      `json:"outputs"`
	Omissions        []string              `json:"omissions"`
}
type RunTraceIdentity struct {
	WorkspaceID string `json:"workspaceId"`
	ActorID     string `json:"actorId"`
	ProjectID   string `json:"projectId"`
	BranchID    string `json:"branchId"`
	RunID       string `json:"runId"`
}
type RunTraceRun struct {
	Revision  int64     `json:"revision"`
	State     State     `json:"state"`
	Modality  string    `json:"modality"`
	CreatedAt time.Time `json:"createdAt"`
}
type RunTraceSource struct {
	Available bool             `json:"available"`
	ReadOnly  bool             `json:"readOnly"`
	Targets   []RunTraceTarget `json:"targets"`
}
type RunTraceTarget struct {
	EntityID string `json:"entityId"`
	Revision int64  `json:"revision"`
}
type RunTraceConversation struct {
	ThreadID string `json:"threadId"`
	TurnID   string `json:"turnId"`
}
type RunTraceProduction struct {
	PlanID     string `json:"planId"`
	RunID      string `json:"runId"`
	TaskID     string `json:"taskId,omitempty"`
	Generation int    `json:"generation,omitempty"`
}
type RunTraceCommand struct {
	CommandID string `json:"commandId"`
	EventID   int64  `json:"eventId"`
}
type RunTraceOutput struct {
	EntityID     string           `json:"entityId"`
	TakeID       string           `json:"takeId"`
	TakeRevision int64            `json:"takeRevision"`
	AssetID      string           `json:"assetId"`
	SHA256       string           `json:"sha256"`
	Selected     bool             `json:"selected"`
	Status       string           `json:"status"`
	Registration RunTraceCommand  `json:"registration"`
	Adoption     *RunTraceCommand `json:"adoption,omitempty"`
	Usages       []RunTraceUsage  `json:"usages"`
}
type RunTraceRate struct {
	Numerator   int64 `json:"numerator"`
	Denominator int64 `json:"denominator"`
}
type RunTraceUsage struct {
	UsageID        string       `json:"usageId"`
	Revision       int64        `json:"revision"`
	TargetEntityID string       `json:"targetEntityId"`
	TakeID         string       `json:"takeId"`
	TrackID        string       `json:"trackId"`
	Kind           string       `json:"kind"`
	StartTick      int64        `json:"startTick"`
	SourceInTick   int64        `json:"sourceInTick"`
	DurationTick   int64        `json:"durationTick"`
	Timebase       int64        `json:"timebase"`
	SourceTimebase int64        `json:"sourceTimebase"`
	PlaybackRate   RunTraceRate `json:"playbackRate"`
}
