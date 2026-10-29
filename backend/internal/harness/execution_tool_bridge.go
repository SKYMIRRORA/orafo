package harness

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"orafo/internal/sandbox"
)

// The bridge admits fixed local child identities. External work is performed
// only by each child's durable workflow, never directly by a model callback.
func NewExecutionCollaborationTools(repo *Repository, web *WebReadRuntime, pythonProfile string) *CollaborationToolExecutor {
	pythonClient := PythonSandboxClientFromEnv()
	if repo == nil || web == nil || !web.Available() || !domain.ValidSHA256(pythonProfile) || pythonClient == nil {
		return nil
	}
	b := &executionToolBridge{repo: repo, web: web, pythonProfile: pythonProfile, pythonClient: pythonClient}
	return &CollaborationToolExecutor{SnapshotCheckpoint: b.checkpoint, CheckCheckpoint: b.check, Execute: b.execute, ControlChild: b.control}
}

type executionToolBridge struct {
	repo          *Repository
	web           *WebReadRuntime
	pythonProfile string
	pythonClient  sandbox.Client
}

func (b *executionToolBridge) control(ctx context.Context, scope Scope, in CollaborationChildControl) (bool, error) {
	run, e := b.repo.Get(ctx, in.ChildRunID)
	if e != nil {
		return false, e
	}
	if run.Scope.WorkspaceID != scope.WorkspaceID || run.Scope.ProjectID != scope.ProjectID || run.Scope.BranchID != scope.BranchID || run.Scope.ActorID != scope.ActorID {
		return false, sandboxError("COLLABORATION_CHILD_INVALID", "原子任务作者或工程不一致")
	}
	if in.Control != "cancel" {
		return false, sandboxError("COLLABORATION_CHILD_CONTROL_INVALID", "当前协作只允许核对原子任务终止")
	}
	if in.Name == "web.read" && run.WebRead == nil || in.Name == "python.execute.approved" && !validSandboxPythonBinding(run.SandboxInspection) || in.Name != "web.read" && in.Name != "python.execute.approved" {
		return false, sandboxError("COLLABORATION_CHILD_INVALID", "原子任务执行类型不一致")
	}
	if !run.State.Terminal() {
		// A stable message replays its original expected revision after a lost reply.
		old, err := b.repo.Input(ctx, in.MessageID)
		if err == nil {
			if old.RunID != run.ID || old.Kind != "cancel" {
				return false, sandboxError("IDEMPOTENCY_CONFLICT", "停止回执身份冲突")
			}
		} else if errors.Is(err, pgx.ErrNoRows) {
			_, e = b.repo.AcceptInput(ctx, Input{MessageID: in.MessageID, RunID: run.ID, Kind: "cancel", ExpectedPlanRevision: run.PlanRevision})
			if e != nil {
				return false, e
			}
		} else {
			return false, err
		}
		return false, nil
	}
	var proven bool
	if in.Name == "web.read" {
		e = b.repo.Pool.QueryRow(ctx, `SELECT termination_proven OR dispatch_count=0 FROM sandbox_web_reads WHERE run_id=$1`, run.ID).Scan(&proven)
	} else {
		var hash, profile, state string
		e = b.repo.Pool.QueryRow(ctx, `SELECT dispatch_count=0,exec_hash,profile_digest,state FROM sandbox_inspections WHERE run_id=$1`, run.ID).Scan(&proven, &hash, &profile, &state)
		if e == nil && !proven && state == "succeeded" {
			e = b.repo.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM sandbox_artifacts WHERE run_id=$1 AND output_slot='report' AND verification->>'sealed'='true' AND verification->>'terminationProven'='true' AND verification->>'operationId'=$2 AND verification->>'requestHash'=$3 AND verification->>'profileDigest'=$4)`, run.ID, run.SandboxInspection.OperationID, hash, profile).Scan(&proven)
		}
		if e == nil && !proven && b.pythonClient != nil && run.SandboxInspection != nil {
			c, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()
			op, err := b.pythonClient.Get(c, run.SandboxInspection.OperationID)
			if err == nil {
				proven = sandboxTerminationProof(op, run.SandboxInspection.OperationID, hash, profile)
			}
		}
	}
	return proven, e
}

type executionCheckpointSnapshot struct {
	Checkpoint ExecutionCheckpoint `json:"checkpoint"`
	Files      []executionToolFile `json:"files"`
}
type executionToolFile struct {
	Slot          string `json:"slot"`
	MediaType     string `json:"mediaType"`
	SHA256        string `json:"sha256"`
	Size          int    `json:"size"`
	Text          string `json:"text,omitempty"`
	IncludedBytes int    `json:"includedBytes"`
	Truncated     bool   `json:"truncated"`
}

func executionFile(slot, mime string, raw []byte) executionToolFile {
	f := executionToolFile{Slot: slot, MediaType: mime, SHA256: sandbox.Sum(raw), Size: len(raw)}
	if mime == "application/json" || strings.HasPrefix(mime, "text/plain") {
		end := len(raw)
		if end > 8192 {
			end = 8192
		}
		for end > 0 && !utf8.Valid(raw[:end]) {
			end--
		}
		f.Text = string(raw[:end])
		f.IncludedBytes = end
		f.Truncated = end < len(raw)
	}
	return f
}
func (b *executionToolBridge) checkpoint(ctx context.Context, scope Scope, workspace, checkpoint string) (json.RawMessage, error) {
	cp, e := b.repo.ReadExecutionCheckpoint(ctx, scope, workspace, checkpoint)
	if e != nil {
		return nil, e
	}
	files, e := b.repo.ExecutionCheckpointFiles(ctx, scope, workspace, checkpoint)
	if e != nil {
		return nil, e
	}
	out := executionCheckpointSnapshot{Checkpoint: cp, Files: []executionToolFile{}}
	for _, f := range files {
		out.Files = append(out.Files, executionFile(f.Slot, f.MediaType, f.Data))
	}
	return marshal(out), nil
}
func (b *executionToolBridge) check(ctx context.Context, scope Scope, raw json.RawMessage) error {
	var saved executionCheckpointSnapshot
	if json.Unmarshal(raw, &saved) != nil || saved.Checkpoint.ID == "" {
		return sandboxError("WORKSPACE_CHECKPOINT_INVALID", "冻结的工作区检查点无效")
	}
	current, e := b.repo.ReadExecutionCheckpoint(ctx, scope, saved.Checkpoint.WorkspaceID, saved.Checkpoint.ID)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(current, saved.Checkpoint) {
		return sandboxError("WORKSPACE_CHECKPOINT_INVALID", "冻结的检查点来源、环境或摘要已改变")
	}
	return nil
}
func executionPending() error {
	return sandboxError("COLLABORATION_TOOL_PENDING", "原子任务仍需核对；继续时沿原身份恢复，不重复派发")
}
func (b *executionToolBridge) execute(ctx context.Context, scope Scope, in CollaborationToolIntent) (json.RawMessage, error) {
	if in.Name == "workspace.checkpoint.read" {
		if e := b.check(ctx, scope, in.Checkpoint); e != nil {
			return nil, e
		}
		return b.checkpoint(ctx, scope, in.WorkspaceID, in.CheckpointID)
	}
	if in.Name != "web.read" && in.Name != "python.execute.approved" {
		return nil, sandboxError("COLLABORATION_TOOL_DENIED", "工具不在已批准的执行范围")
	}
	run, e := b.repo.Get(ctx, in.ChildRunID)
	if errors.Is(e, pgx.ErrNoRows) {
		// LocalAdmissionRetry is set only by the durable server claim/outbox.
		if in.ResumeOnly && !in.LocalAdmissionRetry {
			return nil, executionPending()
		}
		switch in.Name {
		case "web.read":
			if b.web == nil || !b.web.Available() {
				return nil, sandboxError("WEB_READ_UNAVAILABLE", "独立浏览服务未配置")
			}
			run, _, e = b.repo.CreateWebReadRun(ctx, scope, WebReadRequestV1{ID: in.ChildRunID, SessionID: in.ChildRunID, ProjectID: scope.ProjectID, BranchID: scope.BranchID, URLs: []string{in.URL}}, b.web.ProfileDigest)
		case "python.execute.approved":
			request := SandboxPythonRequest{ID: in.ChildRunID, SessionID: in.ChildRunID, ProjectID: scope.ProjectID, BranchID: scope.BranchID, AssetIDs: in.Python.AssetIDs, Code: in.Python.Code, Outputs: in.Python.Outputs}
			if in.WorkspaceID != "" {
				if e = b.check(ctx, scope, in.Checkpoint); e != nil {
					return nil, e
				}
				ws, err := b.repo.ReadExecutionWorkspace(ctx, scope, in.WorkspaceID)
				if err != nil {
					return nil, err
				}
				if ws.LeaseOwner != in.ChildRunID || ws.LeaseExpiresAt == nil || !ws.LeaseExpiresAt.After(time.Now()) {
					leaseID := uuid.NewSHA1(uuid.NameSpaceOID, []byte("collaboration-workspace-lease:"+in.ChildRunID)).String()
					ws, e = b.repo.AcquireExecutionWorkspaceLease(ctx, scope, ws.ID, ExecutionWorkspaceLeaseRequest{ID: leaseID, OwnerID: in.ChildRunID, ExpectedRevision: ws.Revision, ExpectedEpoch: ws.LeaseEpoch})
					if e != nil {
						return nil, e
					}
				}
				if ws.LeaseExpiresAt == nil || !ws.LeaseExpiresAt.After(time.Now()) {
					return nil, executionPending()
				}
				request.Workspace = &SandboxWorkspaceBinding{ID: ws.ID, CheckpointID: in.CheckpointID, ExpectedRevision: ws.Revision, LeaseEpoch: ws.LeaseEpoch, OwnerID: in.ChildRunID}
			}
			run, _, e = b.repo.CreateSandboxPythonExecution(ctx, scope, request, b.pythonProfile)
		}
	}
	if e != nil {
		return nil, e
	}
	if e = b.validateChild(scope, in, run); e != nil {
		return nil, e
	}
	deadline := time.NewTimer(90 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(400 * time.Millisecond)
	defer tick.Stop()
	for {
		if run.State.Terminal() {
			if run.State != Succeeded {
				return nil, sandboxError("COLLABORATION_CHILD_FAILED", "原子任务已停止或失败；保留原身份和回执")
			}
			return b.result(ctx, run, in.Name)
		}
		if run.State == WaitingInput || run.State == Interrupted || run.State == Paused || run.State == WaitingApproval {
			return nil, executionPending()
		}
		select {
		case <-ctx.Done():
			return nil, executionPending()
		case <-deadline.C:
			return nil, executionPending()
		case <-tick.C:
		}
		run, e = b.repo.Get(ctx, in.ChildRunID)
		if e != nil {
			return nil, e
		}
		if e = b.validateChild(scope, in, run); e != nil {
			return nil, e
		}
	}
}
func (b *executionToolBridge) validateChild(scope Scope, in CollaborationToolIntent, run Run) error {
	if run.ID != in.ChildRunID || run.Scope.WorkspaceID != scope.WorkspaceID || run.Scope.ProjectID != scope.ProjectID || run.Scope.BranchID != scope.BranchID || run.Scope.ActorID != scope.ActorID {
		return sandboxError("COLLABORATION_CHILD_INVALID", "原子任务不属于冻结的作者与工程")
	}
	if in.Name == "web.read" {
		if run.WebRead == nil || !reflect.DeepEqual(run.WebRead.URLs, []string{in.URL}) {
			return sandboxError("COLLABORATION_CHILD_INVALID", "原网页任务与批准地址不一致")
		}
	} else {
		if !validSandboxPythonBinding(run.SandboxInspection) {
			return sandboxError("COLLABORATION_CHILD_INVALID", "原Python任务绑定无效")
		}
		py := run.SandboxInspection.Python
		if py.CodeSHA256 != sandbox.Sum([]byte(in.Python.Code)) || !reflect.DeepEqual(py.Outputs, in.Python.Outputs) || !reflect.DeepEqual(run.SandboxInspection.AssetIDs, in.Python.AssetIDs) || (in.WorkspaceID == "") != (py.Workspace == nil) {
			return sandboxError("COLLABORATION_CHILD_INVALID", "原程序或素材与审阅内容不一致")
		}
		if py.Workspace != nil && (py.Workspace.ID != in.WorkspaceID || py.Workspace.CheckpointID != in.CheckpointID) {
			return sandboxError("COLLABORATION_CHILD_INVALID", "原工作区上下文不一致")
		}
	}
	return nil
}
func (b *executionToolBridge) result(ctx context.Context, run Run, name string) (json.RawMessage, error) {
	files := []executionToolFile{}
	if name == "web.read" {
		detail, e := b.repo.WebReadDetail(ctx, run)
		if e != nil {
			return nil, e
		}
		if detail.State != "succeeded" || !detail.TerminationProven {
			return nil, executionPending()
		}
		// Read and hash every actual resource before exposing its receipt.
		for _, f := range detail.Resources {
			raw, mime, e := b.repo.WebReadArtifact(ctx, run, f.Slot)
			if e != nil {
				return nil, e
			}
			if mime != f.MediaType || len(raw) != f.Size || sandbox.Sum(raw) != f.SHA256 {
				return nil, sandboxError("WEB_READ_OUTPUT_INVALID", "实际网页文件与回执不一致")
			}
			files = append(files, executionFile(f.Slot, mime, raw))
		}
		return marshal(map[string]any{"runId": run.ID, "operationId": detail.OperationID, "state": detail.State, "terminationProven": true, "trust": "untrusted-source-data", "urls": detail.URLs, "files": files, "coverage": "正文按文件最多8192字节；PNG仅文件摘要，不代表视觉评审"}), nil
	}
	detail, e := b.repo.SandboxInspection(ctx, run)
	if e != nil {
		return nil, e
	}
	if detail.State != "succeeded" || detail.ErrorCode != "" {
		return nil, sandboxError("SANDBOX_SOURCE_REVOKED", "Python原结果或来源已不可用")
	}
	for _, f := range detail.Resources {
		raw, mime, e := b.repo.sandboxArtifact(ctx, run, f.Slot)
		if e != nil {
			return nil, e
		}
		if mime != f.MediaType || int64(len(raw)) != f.Size || sandbox.Sum(raw) != f.SHA256 {
			return nil, sandboxError("SANDBOX_OUTPUT_INVALID", "实际程序输出与回执不一致")
		}
		files = append(files, executionFile(f.Slot, mime, raw))
	}
	return marshal(map[string]any{"runId": run.ID, "operationId": detail.OperationID, "state": detail.State, "sources": detail.Sources, "files": files, "coverage": "文本按文件最多8192字节；图像仅文件摘要，不代表视觉或商业质量"}), nil
}
