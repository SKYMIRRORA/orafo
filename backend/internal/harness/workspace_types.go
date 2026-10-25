package harness

import (
	"encoding/json"
	"orafo/internal/domain"
	"strings"
	"time"
)

type ExecutionWorkspaceCommand struct {
	ID          string          `json:"id"`
	Kind        string          `json:"kind"`
	RequestHash string          `json:"requestHash"`
	Response    json.RawMessage `json:"response"`
	CreatedAt   time.Time       `json:"createdAt"`
}

const ExecutionWorkspaceLeaseSeconds = 300
const ExecutionWorkspaceRetentionDays = 7
const ExecutionWorkspaceMaxCheckpoints = 10

// The caller supplies only IDs, CAS and the exact original owner Run. Hashes
// in a saved Run are checked against server-owned immutable checkpoint bytes.
type SandboxWorkspaceBinding struct {
	ID               string `json:"id"`
	CheckpointID     string `json:"checkpointId"`
	ExpectedRevision int64  `json:"expectedRevision"`
	LeaseEpoch       int64  `json:"leaseEpoch"`
	OwnerID          string `json:"ownerId"`
	CheckpointSHA256 string `json:"checkpointSHA256,omitempty"`
	ProfileDigest    string `json:"profileDigest,omitempty"`
}
type ExecutionWorkspace struct {
	ID                 string     `json:"id"`
	Scope              Scope      `json:"scope"`
	Name               string     `json:"name"`
	ProfileDigest      string     `json:"profileDigest"`
	Revision           int64      `json:"revision"`
	LeaseEpoch         int64      `json:"leaseEpoch"`
	LeaseOwner         string     `json:"leaseOwner,omitempty"`
	LeaseExpiresAt     *time.Time `json:"leaseExpiresAt,omitempty"`
	ActiveCheckpointID string     `json:"activeCheckpointId,omitempty"`
	CreatedAt          time.Time  `json:"createdAt"`
	ExpiresAt          time.Time  `json:"expiresAt"`
}
type ExecutionWorkspaceFile struct {
	Slot      string `json:"slot"`
	MediaType string `json:"mediaType"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
}
type ExecutionCheckpoint struct {
	SchemaVersion      int                      `json:"schemaVersion"`
	ID                 string                   `json:"id"`
	WorkspaceID        string                   `json:"workspaceId"`
	ParentCheckpointID string                   `json:"parentCheckpointId,omitempty"`
	ProfileDigest      string                   `json:"profileDigest"`
	SourceRunID        string                   `json:"sourceRunId"`
	SourceOperationID  string                   `json:"sourceOperationId"`
	CodeSHA256         string                   `json:"codeSHA256"`
	Sources            []SandboxSource          `json:"sources"`
	Files              []ExecutionWorkspaceFile `json:"files"`
	CreatedAt          time.Time                `json:"createdAt"`
	ExpiresAt          time.Time                `json:"expiresAt"`
	SHA256             string                   `json:"sha256"`
}
type CreateExecutionWorkspaceRequest struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	BranchID  string `json:"branchId"`
	Name      string `json:"name"`
}
type ExecutionWorkspaceLeaseRequest struct {
	ID               string `json:"id"`
	OwnerID          string `json:"ownerId"`
	ExpectedRevision int64  `json:"expectedRevision"`
	ExpectedEpoch    int64  `json:"expectedEpoch"`
}
type SaveExecutionCheckpointRequest struct {
	ID               string `json:"id"`
	RunID            string `json:"runId"`
	ExpectedRevision int64  `json:"expectedRevision"`
	LeaseEpoch       int64  `json:"leaseEpoch"`
}
type RestoreExecutionCheckpointRequest struct {
	ID               string `json:"id"`
	CheckpointID     string `json:"checkpointId"`
	ExpectedRevision int64  `json:"expectedRevision"`
	LeaseEpoch       int64  `json:"leaseEpoch"`
	OwnerID          string `json:"ownerId"`
}

func validWorkspaceBinding(v *SandboxWorkspaceBinding, runID string) bool {
	return v == nil || personalID(v.ID) && (v.CheckpointID == "" || personalID(v.CheckpointID)) && v.ExpectedRevision > 0 && v.LeaseEpoch > 0 && v.OwnerID == runID && (v.CheckpointSHA256 == "" || domain.ValidSHA256(v.CheckpointSHA256)) && (v.ProfileDigest == "" || domain.ValidSHA256(v.ProfileDigest))
}
func validWorkspaceCreate(v CreateExecutionWorkspaceRequest) bool {
	return personalID(v.ID) && personalID(v.ProjectID) && personalID(v.BranchID) && strings.TrimSpace(v.Name) != "" && len([]rune(v.Name)) <= 80
}
