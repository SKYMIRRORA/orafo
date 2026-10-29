package harness

import (
	"orafo/internal/gateway"
	"time"
)

type SkillInstall struct {
	ID               string    `json:"id"`
	WorkspaceID      string    `json:"workspaceId"`
	ProjectID        string    `json:"projectId"`
	SourceNamespace  string    `json:"sourceNamespace"`
	SkillID          string    `json:"skillId"`
	SelectedVersion  string    `json:"selectedVersion"`
	Status           string    `json:"status"`
	Revision         int64     `json:"revision"`
	DependencyLockID string    `json:"dependencyLockId,omitempty"`
	CreatedBy        string    `json:"createdBy"`
	UpdatedBy        string    `json:"updatedBy"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}
type MethodDependency struct {
	Kind            string              `json:"kind"`
	ID              string              `json:"id"`
	Label           string              `json:"label"`
	Available       bool                `json:"available"`
	Reason          string              `json:"reason,omitempty"`
	Model           string              `json:"model,omitempty"`
	ConfigurationID string              `json:"configurationId,omitempty"`
	Capability      *gateway.Capability `json:"capability,omitempty"`
}
type MethodDependencyLock struct {
	Schema       int                `json:"schema"`
	ID           string             `json:"id"`
	InstallID    string             `json:"installId"`
	SkillRef     string             `json:"skillRef"`
	SkillHash    string             `json:"skillHash"`
	Skill        Skill              `json:"skill"`
	Dependencies []MethodDependency `json:"dependencies"`
	Digest       string             `json:"digest"`
	CreatedAt    time.Time          `json:"createdAt"`
}
type MethodDifference struct {
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Before any    `json:"before,omitempty"`
	After  any    `json:"after,omitempty"`
}
type MethodInstallPreview struct {
	InstallID        string                `json:"installId"`
	Schema           int                   `json:"schema"`
	ProjectID        string                `json:"projectId"`
	ActorID          string                `json:"actorId"`
	Kind             string                `json:"kind"`
	Install          *SkillInstall         `json:"install,omitempty"`
	TargetRef        string                `json:"targetRef"`
	Target           *Skill                `json:"target,omitempty"`
	Dependencies     []MethodDependency    `json:"dependencies"`
	Differences      []MethodDifference    `json:"differences"`
	Ready            bool                  `json:"ready"`
	Writable         bool                  `json:"writable"`
	Blockers         []string              `json:"blockers"`
	Warnings         []string              `json:"warnings"`
	ExpectedRevision int64                 `json:"expectedRevision"`
	Digest           string                `json:"digest"`
	Lock             *MethodDependencyLock `json:"-"`
}
type MethodInstallCommand struct {
	ID               string `json:"commandId"`
	ProjectID        string `json:"projectId"`
	InstallID        string `json:"installId"`
	Kind             string `json:"kind"`
	TargetRef        string `json:"targetRef,omitempty"`
	ExpectedRevision int64  `json:"expectedRevision"`
	PreviewDigest    string `json:"previewDigest,omitempty"`
}
type MethodInstallReceipt struct {
	RequestProof     *MethodInstallRequestProof `json:"requestProof"`
	RunID            string                     `json:"runId,omitempty"`
	RunRevision      int64                      `json:"runRevision,omitempty"`
	ID               string                     `json:"commandId"`
	ActorID          string                     `json:"actorId"`
	ProjectID        string                     `json:"projectId"`
	Kind             string                     `json:"kind"`
	InstallID        string                     `json:"installId"`
	Revision         int64                      `json:"revision"`
	Status           string                     `json:"status"`
	SelectedVersion  string                     `json:"selectedVersion"`
	DependencyLockID string                     `json:"dependencyLockId,omitempty"`
	PayloadHash      string                     `json:"-"`
	CreatedAt        time.Time                  `json:"createdAt"`
}
type MethodInstallRequestProof struct {
	SchemaVersion int                  `json:"schemaVersion"`
	WorkspaceID   string               `json:"workspaceId"`
	ProjectID     string               `json:"projectId"`
	ActorID       string               `json:"actorId"`
	RequestHash   string               `json:"requestHash"`
	Request       MethodInstallCommand `json:"request"`
}
type MethodRunBinding struct {
	DependencyLock   MethodDependencyLock `json:"dependencyLock"`
	Schema           int                  `json:"schema"`
	RunID            string               `json:"runId"`
	InstallID        string               `json:"installId"`
	InstallRevision  int64                `json:"installRevision"`
	DependencyLockID string               `json:"dependencyLockId"`
	SkillRef         string               `json:"skillRef"`
	SkillHash        string               `json:"skillHash"`
	Kind             string               `json:"kind"`
	CommandID        string               `json:"commandId,omitempty"`
	CreatedAt        time.Time            `json:"createdAt"`
}
type MethodInstallView struct {
	Lock           *MethodDependencyLock `json:"lock,omitempty"`
	Install        SkillInstall          `json:"install"`
	Selected       *Skill                `json:"selected,omitempty"`
	Dependencies   []MethodDependency    `json:"dependencies"`
	Blockers       []string              `json:"blockers"`
	Usable         bool                  `json:"usable"`
	HistoricalRuns int64                 `json:"historicalRuns"`
}
