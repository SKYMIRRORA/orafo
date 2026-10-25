package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/sandbox"
	"reflect"
)

func (r *Repository) CreateSandboxPythonExecution(ctx context.Context, scope Scope, in SandboxPythonRequest, profileDigest string) (Run, bool, error) {
	if e := validSandboxPythonRequest(in); e != nil {
		return Run{}, false, e
	}
	if !domain.ValidSHA256(profileDigest) {
		return Run{}, false, sandboxError("SANDBOX_PYTHON_UNAVAILABLE", "Python环境摘要未固定，未准入执行")
	}
	scope.ProjectID, scope.BranchID = in.ProjectID, in.BranchID
	scope.ObjectIDs, scope.AllowedTools = []string{}, []string{}
	scope.AllowGeneration = false
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return Run{}, false, e
	}
	defer tx.Rollback(ctx)
	if e = r.CheckCollaborationChildAdmissionTx(ctx, tx, scope, in.ID); e != nil {
		return Run{}, false, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return Run{}, false, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "sandbox-admit:"+in.ID); e != nil {
		return Run{}, false, e
	}
	var raw []byte
	var owner, workspace, purpose string
	e = tx.QueryRow(ctx, `SELECT i.request,r.actor_id,r.workspace_id,i.purpose FROM sandbox_inspections i JOIN runtime_runs r ON r.id=i.run_id WHERE i.run_id=$1`, in.ID).Scan(&raw, &owner, &workspace, &purpose)
	if e == nil {
		var old SandboxPythonRequest
		if json.Unmarshal(raw, &old) != nil || purpose != SandboxPythonPurpose || owner != scope.ActorID || workspace != scope.WorkspaceID || !reflect.DeepEqual(old, in) {
			return Run{}, false, sandboxError("IDEMPOTENCY_CONFLICT", "原执行身份已绑定另一份程序或输入")
		}
		original, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, in.ID))
		if err != nil {
			return Run{}, false, err
		}
		if !validSandboxPythonBinding(original.SandboxInspection) {
			return Run{}, false, sandboxError("SANDBOX_PYTHON_INPUT_INVALID", "原Python执行绑定无法核对")
		}
		return original, false, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return Run{}, false, e
	}
	sources, e := r.sandboxSourcesTx(ctx, tx, scope, in.AssetIDs)
	if e != nil {
		return Run{}, false, e
	}
	workspaceBinding, e := r.freezeWorkspaceContextTx(ctx, tx, scope, in, sources, profileDigest)
	if e != nil {
		return Run{}, false, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "membership-inspect:"+scope.WorkspaceID); e != nil {
		return Run{}, false, e
	}
	if e = data.AdmitInspection(ctx, tx, scope.WorkspaceID); e != nil {
		var de *domain.Error
		if errors.As(e, &de) {
			return Run{}, false, sandboxError("MEMBERSHIP_CAPACITY", de.Message)
		}
		return Run{}, false, e
	}
	binding := &SandboxBinding{SchemaVersion: 1, Purpose: SandboxPythonPurpose, AssetIDs: append([]string{}, in.AssetIDs...), OperationID: uuid.NewSHA1(uuid.NameSpaceOID, []byte("orafo-sandbox-python-operation-v1:"+in.ID)).String(), Sources: sources, Python: &SandboxPythonBinding{Profile: sandbox.PythonProfile, ProfileDigest: profileDigest, CodeSHA256: sandbox.Sum([]byte(in.Code)), Outputs: append([]sandbox.PythonOutputSpec{}, in.Outputs...)}}
	run := Run{ID: in.ID, SessionID: in.SessionID, Scope: scope, Goal: "按明确提交的Python代码处理固定素材，保存只读结果；不修改或采用作品", Modality: "inspection", Mode: "discuss", State: Queued, Revision: 1, PlanRevision: 1, Budget: Budget{MaxSteps: 1, MaxDurationSeconds: 900, MaxOutputTokens: 1}, SandboxInspection: binding}
	binding.Python.Workspace = workspaceBinding
	if e = r.insertRun(ctx, tx, run); e != nil {
		return Run{}, false, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO sandbox_inspections(run_id,operation_id,request_hash,request,manifest,purpose) VALUES($1,$2,$3,$4,$5,$6)`, run.ID, binding.OperationID, sandbox.Sum(marshal(in)), marshal(in), marshal(binding), SandboxPythonPurpose); e != nil {
		return Run{}, false, e
	}
	for _, source := range sources {
		if _, e = tx.Exec(ctx, `INSERT INTO sandbox_source_pins(run_id,asset_id,source_generation,sha256,size,use_revision) VALUES($1,$2,$3,$4,$5,$6)`, run.ID, source.AssetID, source.Generation, source.SHA256, source.Size, source.UseRevision); e != nil {
			return Run{}, false, e
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return Run{}, false, e
	}
	saved, e := r.Get(ctx, run.ID)
	return saved, true, e
}

func (r *Repository) sandboxPythonProgram(ctx context.Context, run Run) (*sandbox.PythonProgram, error) {
	if !validSandboxPythonBinding(run.SandboxInspection) {
		return nil, sandboxError("SANDBOX_PYTHON_INPUT_INVALID", "原Python任务的固定绑定无效")
	}
	var raw []byte
	if e := r.Pool.QueryRow(ctx, `SELECT request FROM sandbox_inspections WHERE run_id=$1 AND purpose=$2`, run.ID, SandboxPythonPurpose).Scan(&raw); e != nil {
		return nil, e
	}
	var in SandboxPythonRequest
	if domain.StrictFilmJSON(raw, &in, []string{"id", "sessionId", "projectId", "branchId", "assetIds", "code", "outputs"}) != nil || validSandboxPythonRequest(in) != nil || in.ID != run.ID || in.SessionID != run.SessionID || in.ProjectID != run.Scope.ProjectID || in.BranchID != run.Scope.BranchID || !reflect.DeepEqual(in.AssetIDs, run.SandboxInspection.AssetIDs) || !reflect.DeepEqual(in.Outputs, run.SandboxInspection.Python.Outputs) || sandbox.Sum([]byte(in.Code)) != run.SandboxInspection.Python.CodeSHA256 || !workspaceRequestMatchesBinding(in.Workspace, run.SandboxInspection.Python.Workspace) {
		return nil, sandboxError("SANDBOX_PYTHON_INPUT_INVALID", "原程序或输出合同摘要不一致")
	}
	return &sandbox.PythonProgram{Code: in.Code, SHA256: run.SandboxInspection.Python.CodeSHA256}, nil
}
