package harness

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
	"orafo/internal/pricelist"
	"orafo/internal/sandbox"
)

const CollaborationProfile = "sandbox-research-v1"

type CollaborationLimits struct {
	MaxConcurrent          int `json:"maxConcurrent"`
	MaxModelCalls          int `json:"maxModelCalls"`
	MaxTotalTokens         int `json:"maxTotalTokens"`
	MaxOutputTokensPerCall int `json:"maxOutputTokensPerCall"`
	MaxStepsPerRole        int `json:"maxStepsPerRole"`
	MaxContextBytes        int `json:"maxContextBytes"`
	MaxToolCallsPerRole    int `json:"maxToolCallsPerRole"`
	MaxDurationSeconds     int `json:"maxDurationSeconds"`
}
type CollaborationPython struct {
	AssetIDs []string                   `json:"assetIds"`
	Code     string                     `json:"code"`
	Outputs  []sandbox.PythonOutputSpec `json:"outputs"`
}
type CollaborationRequest struct {
	CommandID              string              `json:"commandId"`
	ProjectID              string              `json:"projectId"`
	BranchID               string              `json:"branchId"`
	TargetObjectID         string              `json:"targetObjectId"`
	ExpectedObjectRevision int64               `json:"expectedObjectRevision"`
	Goal                   string              `json:"goal"`
	URLs                   []string            `json:"urls"`
	Python                 CollaborationPython `json:"python"`
	WorkspaceID            string              `json:"workspaceId,omitempty"`
	CheckpointID           string              `json:"checkpointId,omitempty"`
	Limits                 CollaborationLimits `json:"limits"`
}
type CollaborationQuote struct {
	Version             string `json:"version"`
	SKU                 string `json:"sku"`
	Model               string `json:"model"`
	InputTokensPerCall  int    `json:"inputTokensPerCall"`
	OutputTokensPerCall int    `json:"outputTokensPerCall"`
	CreditsPerCall      int64  `json:"creditsPerCall"`
	MaxCredits          int64  `json:"maxCredits"`
	Digest              string `json:"digest"`
}
type CollaborationPrepared struct {
	CommandID        string               `json:"commandId"`
	InputDigest      string               `json:"inputDigest"`
	ConfigurationID  string               `json:"configurationId"`
	Model            string               `json:"model"`
	Scope            Scope                `json:"scope"`
	Request          CollaborationRequest `json:"request"`
	Source           ProductionFrozen     `json:"source"`
	AssetSources     []SandboxSource      `json:"assetSources"`
	Checkpoint       json.RawMessage      `json:"checkpoint,omitempty"`
	CodeSHA256       string               `json:"codeSHA256"`
	Quote            CollaborationQuote   `json:"quote"`
	Roles            []ProductionRole     `json:"roles"`
	ApprovalRequired bool                 `json:"approvalRequired"`
	CreatedAt        time.Time            `json:"createdAt"`
}
type CollaborationAdmission struct {
	CommandID           string `json:"commandId"`
	PrepareCommandID    string `json:"prepareCommandId"`
	ExpectedInputDigest string `json:"expectedInputDigest"`
	ExpectedQuoteDigest string `json:"expectedQuoteDigest"`
	ApproveMaxCredits   int64  `json:"approveMaxCredits"`
}
type CollaborationDependency struct {
	TaskID       string                 `json:"taskId"`
	LocalID      string                 `json:"localId"`
	Generation   int                    `json:"generation"`
	RunID        string                 `json:"runId"`
	ArtifactID   string                 `json:"artifactId"`
	SHA256       string                 `json:"sha256"`
	Result       json.RawMessage        `json:"result"`
	ToolReceipts []CollaborationReceipt `json:"toolReceipts"`
}
type CollaborationContext struct {
	PlanID       string                    `json:"planId"`
	TaskID       string                    `json:"taskId"`
	RunID        string                    `json:"runId"`
	Generation   int                       `json:"generation"`
	RoleID       string                    `json:"roleId"`
	InputDigest  string                    `json:"inputDigest"`
	Prepared     CollaborationPrepared     `json:"prepared"`
	Dependencies []CollaborationDependency `json:"dependencies"`
}
type CollaborationReceipt struct {
	RunID      string          `json:"runId"`
	Step       int             `json:"step"`
	CallID     string          `json:"callId"`
	Name       string          `json:"name"`
	ChildRunID string          `json:"childRunId,omitempty"`
	State      string          `json:"state"`
	SHA256     string          `json:"sha256"`
	Result     json.RawMessage `json:"result,omitempty"`
}
type CollaborationModelCall struct {
	OperationID   string `json:"operationId"`
	RunID         string `json:"runId"`
	InputTokens   int    `json:"reservedInputTokens"`
	OutputTokens  int    `json:"reservedOutputTokens"`
	Credits       int64  `json:"reservedCredits"`
	RequestSHA256 string `json:"requestSHA256"`
	RenderSHA256  string `json:"renderSHA256"`
}
type CollaborationResult struct {
	InputDigest string   `json:"inputDigest"`
	RoleID      string   `json:"roleId"`
	Summary     string   `json:"summary"`
	Findings    []string `json:"findings"`
	ReceiptIDs  []string `json:"receiptIds"`
	Verdict     string   `json:"verdict"`
}

// Execute receives only the approved immutable intent. A claimed asynchronous
// operation is recovered by GET of ChildRunID. The internal outbox may retry
// local database admission under the same ID; it never retries an external POST.
type CollaborationToolIntent struct {
	Name                string              `json:"name"`
	ChildRunID          string              `json:"childRunId"`
	ResumeOnly          bool                `json:"resumeOnly"`
	LocalAdmissionRetry bool                `json:"-"`
	URL                 string              `json:"url,omitempty"`
	Python              CollaborationPython `json:"python,omitempty"`
	WorkspaceID         string              `json:"workspaceId,omitempty"`
	CheckpointID        string              `json:"checkpointId,omitempty"`
	Checkpoint          json.RawMessage     `json:"checkpoint,omitempty"`
}
type CollaborationToolExecutor struct {
	SnapshotCheckpoint func(context.Context, Scope, string, string) (json.RawMessage, error)
	CheckCheckpoint    func(context.Context, Scope, json.RawMessage) error
	Execute            func(context.Context, Scope, CollaborationToolIntent) (json.RawMessage, error)
	ControlChild       func(context.Context, Scope, CollaborationChildControl) (bool, error)
}
type CollaborationChildControl struct {
	ChildRunID string
	Name       string
	Control    string
	MessageID  string
}

func CollaborationRoles() []ProductionRole {
	return []ProductionRole{
		{ID: "researcher", Revision: 1, Name: "研究员", Responsibility: "读取固定来源、公开网页和工作区，保留证据与缺口", Recipes: []string{"provider.text"}, OutputContract: "研究候选和实际来源回执"},
		{ID: "analyst", Revision: 1, Name: "分析员", Responsibility: "独立读取研究候选，以已审阅程序计算并形成结论候选", Recipes: []string{"provider.text"}, OutputContract: "分析候选及原Python执行回执"},
		{ID: "reviewer", Revision: 1, Name: "独立审阅者", Responsibility: "读取实际研究、计算与分析候选，独立指出证据缺口", Recipes: []string{"provider.text"}, OutputContract: "审阅建议，不代表用户采用"},
	}
}
func collaborationHash(v any) string {
	raw := marshal(v)
	var canonical any
	if json.Unmarshal(raw, &canonical) == nil {
		raw = marshal(canonical)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
func collaborationChildID(run string, step int, call, name string) string {
	return uuid.NewSHA1(uuid.NameSpaceOID, marshal([]any{CollaborationProfile, run, step, call, name})).String()
}
func isCollaborationRun(r Run) bool {
	return r.ProductionDomain != nil && r.ProductionDomain.Kind == CollaborationProfile
}
func collaborationError(code, message string) error { return &RuntimeError{code, message} }
func (in CollaborationRequest) validate() error {
	for _, id := range []string{in.CommandID, in.ProjectID, in.BranchID, in.TargetObjectID} {
		if _, e := uuid.Parse(id); e != nil {
			return collaborationError("COLLABORATION_INPUT_INVALID", "固定请求、项目、分支和对象必须是有效UUID")
		}
	}
	l := in.Limits
	if strings.TrimSpace(in.Goal) == "" || len(in.Goal) > 8000 || in.ExpectedObjectRevision < 1 || l.MaxConcurrent < 1 || l.MaxConcurrent > 3 || l.MaxModelCalls < 3 || l.MaxModelCalls > 48 || l.MaxStepsPerRole < 2 || l.MaxStepsPerRole > 16 || l.MaxOutputTokensPerCall < 128 || l.MaxOutputTokensPerCall > 8192 || l.MaxContextBytes < 8192 || l.MaxContextBytes > 131072 || l.MaxToolCallsPerRole < 1 || l.MaxToolCallsPerRole > 16 || l.MaxTotalTokens < 1024 || l.MaxTotalTokens > 4<<20 || l.MaxDurationSeconds < 60 || l.MaxDurationSeconds > 3600 {
		return collaborationError("COLLABORATION_LIMIT_INVALID", "请明确三岗调用、总tokens、上下文、工具、并发和时限上限")
	}
	if (in.WorkspaceID == "") != (in.CheckpointID == "") {
		return collaborationError("COLLABORATION_CHECKPOINT_REQUIRED", "持久工作区必须明确固定checkpoint")
	}
	if in.WorkspaceID != "" {
		for _, id := range []string{in.WorkspaceID, in.CheckpointID} {
			if _, e := uuid.Parse(id); e != nil {
				return collaborationError("COLLABORATION_INPUT_INVALID", "工作区和checkpoint身份无效")
			}
		}
	}
	py := SandboxPythonRequest{ID: in.CommandID, SessionID: in.CommandID, ProjectID: in.ProjectID, BranchID: in.BranchID, AssetIDs: in.Python.AssetIDs, Code: in.Python.Code, Outputs: in.Python.Outputs}
	if e := validSandboxPythonRequest(py); e != nil {
		return e
	}
	return ValidateWebReadRequestV1(WebReadRequestV1{ID: in.CommandID, SessionID: in.CommandID, ProjectID: in.ProjectID, BranchID: in.BranchID, URLs: in.URLs})
}
func collaborationQuote(model string, l CollaborationLimits) (CollaborationQuote, error) {
	q, e := pricelist.QuoteCall(pricelist.Call{Modality: "text", Model: model, InputTokens: l.MaxContextBytes * 2, OutputTokens: l.MaxOutputTokensPerCall})
	if e != nil {
		return CollaborationQuote{}, e
	}
	out := CollaborationQuote{Version: q.Version, SKU: q.SKU, Model: q.Model, InputTokensPerCall: l.MaxContextBytes * 2, OutputTokensPerCall: l.MaxOutputTokensPerCall, CreditsPerCall: q.Credits, MaxCredits: q.Credits * int64(l.MaxModelCalls)}
	out.Digest = collaborationHash(out)
	return out, nil
}
