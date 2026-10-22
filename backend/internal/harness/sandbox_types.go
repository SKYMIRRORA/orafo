package harness

import (
	"context"
	"orafo/internal/sandbox"
	"os"
)

type SandboxInspectionRequest struct {
	ID        string   `json:"id"`
	SessionID string   `json:"sessionId"`
	ProjectID string   `json:"projectId"`
	BranchID  string   `json:"branchId"`
	AssetIDs  []string `json:"assetIds"`
	Purpose   string   `json:"purpose"`
}
type SandboxSource struct {
	AssetID     string `json:"assetId"`
	Name        string `json:"name"`
	MediaType   string `json:"mediaType"`
	SHA256      string `json:"sha256"`
	Size        int64  `json:"size"`
	Generation  int64  `json:"generation"`
	UseRevision int64  `json:"useRevision"`
}
type SandboxBinding struct {
	SchemaVersion int                   `json:"schemaVersion"`
	Purpose       string                `json:"purpose"`
	AssetIDs      []string              `json:"assetIds"`
	OperationID   string                `json:"operationId"`
	Sources       []SandboxSource       `json:"sources"`
	Python        *SandboxPythonBinding `json:"python,omitempty"`
}
type SandboxResource struct {
	Slot      string `json:"slot"`
	MediaType string `json:"mediaType"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
	URL       string `json:"url"`
}
type SandboxInspection struct {
	RunID       string            `json:"runId"`
	OperationID string            `json:"operationId"`
	State       string            `json:"state"`
	Purpose     string            `json:"purpose"`
	Sources     []SandboxSource   `json:"sources"`
	ErrorCode   string            `json:"errorCode,omitempty"`
	Resources   []SandboxResource `json:"resources"`
}

func SandboxClientFromEnv() sandbox.Client {
	if os.Getenv("ORAFO_SANDBOX_URL") == "" || os.Getenv("ORAFO_SANDBOX_TOKEN") == "" {
		return nil
	}
	return sandbox.NewHTTPClient(os.Getenv("ORAFO_SANDBOX_URL"), os.Getenv("ORAFO_SANDBOX_TOKEN"))
}
func sandboxError(code, message string) error { return &RuntimeError{code, message} }

// Separate loader prevents widening image/reference input limits.
type SandboxLoader func(context.Context, Scope, string) ([]byte, error)
