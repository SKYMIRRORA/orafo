package harness

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"orafo/internal/sandbox"
)

const executionWorkspaceColumns = `id::text,workspace_id::text,actor_id::text,project_id::text,branch_id::text,name,profile_digest,revision,lease_epoch,COALESCE(lease_owner::text,''),lease_expires_at,COALESCE(active_checkpoint_id::text,''),created_at,expires_at`

func scanExecutionWorkspace(row pgx.Row) (v ExecutionWorkspace, e error) {
	e = row.Scan(&v.ID, &v.Scope.WorkspaceID, &v.Scope.ActorID, &v.Scope.ProjectID, &v.Scope.BranchID, &v.Name, &v.ProfileDigest, &v.Revision, &v.LeaseEpoch, &v.LeaseOwner, &v.LeaseExpiresAt, &v.ActiveCheckpointID, &v.CreatedAt, &v.ExpiresAt)
	return
}
func (r *Repository) executionWorkspaceTx(ctx context.Context, tx pgx.Tx, scope Scope, id string, lock bool) (ExecutionWorkspace, error) {
	if !personalID(id) {
		return ExecutionWorkspace{}, sandboxError("WORKSPACE_INPUT_INVALID", "工作区编号无效")
	}
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	v, e := scanExecutionWorkspace(tx.QueryRow(ctx, `SELECT `+executionWorkspaceColumns+` FROM sandbox_execution_workspaces WHERE id=$1 AND workspace_id=$2 AND actor_id=$3`+suffix, id, scope.WorkspaceID, scope.ActorID))
	if e != nil {
		return v, e
	}
	if (scope.ProjectID != "" && scope.ProjectID != v.Scope.ProjectID) || (scope.BranchID != "" && scope.BranchID != v.Scope.BranchID) {
		return v, pgx.ErrNoRows
	}
	if e = projectAuthoringAuthority(ctx, tx, v.Scope); e != nil {
		return v, e
	}
	if e = validateBranch(ctx, tx, v.Scope, true); e != nil {
		return v, e
	}
	if !v.ExpiresAt.After(time.Now()) {
		return v, sandboxError("WORKSPACE_EXPIRED", "工作区已过保留期限")
	}
	return v, nil
}
func checkpointDigest(v ExecutionCheckpoint) string { v.SHA256 = ""; return sandbox.Sum(marshal(v)) }
func validCheckpointShape(v ExecutionCheckpoint) bool {
	if v.SchemaVersion != 1 || !personalID(v.ID) || !personalID(v.WorkspaceID) || !personalID(v.SourceRunID) || !personalID(v.SourceOperationID) || !domain.ValidSHA256(v.ProfileDigest) || !domain.ValidSHA256(v.CodeSHA256) || len(v.Files) < 1 || len(v.Files) > 3 || len(v.Sources) < 1 || len(v.Sources) > 16 || v.SHA256 != checkpointDigest(v) {
		return false
	}
	seen := map[string]bool{}
	var bytes int64
	for _, f := range v.Files {
		if _, ok := sandbox.PythonOutputFilename(sandbox.PythonOutputSpec{Slot: f.Slot, MediaType: f.MediaType}); !ok || seen[f.Slot] || f.Size < 1 || f.Size > sandbox.MaxPythonFileBytes || !domain.ValidSHA256(f.SHA256) {
			return false
		}
		seen[f.Slot] = true
		bytes += f.Size
	}
	return bytes <= sandbox.MaxPythonOutputBytes
}
func (r *Repository) executionCheckpointTx(ctx context.Context, tx pgx.Tx, scope Scope, workspaceID, checkpointID string) (ExecutionCheckpoint, ExecutionWorkspace, error) {
	var out ExecutionCheckpoint
	work, e := r.executionWorkspaceTx(ctx, tx, scope, workspaceID, false)
	if e != nil {
		return out, work, e
	}
	if !personalID(checkpointID) {
		return out, work, sandboxError("WORKSPACE_INPUT_INVALID", "检查点编号无效")
	}
	var raw []byte
	var digest string
	var expiry time.Time
	if e = tx.QueryRow(ctx, `SELECT manifest,sha256,expires_at FROM sandbox_execution_checkpoints WHERE execution_workspace_id=$1 AND id=$2`, workspaceID, checkpointID).Scan(&raw, &digest, &expiry); e != nil {
		return out, work, e
	}
	if json.Unmarshal(raw, &out) != nil || !validCheckpointShape(out) || out.ID != checkpointID || out.WorkspaceID != workspaceID || out.SHA256 != digest || !out.ExpiresAt.Equal(expiry) {
		return out, work, sandboxError("WORKSPACE_CHECKPOINT_INVALID", "检查点清单摘要无法核对")
	}
	if !expiry.After(time.Now()) {
		return out, work, sandboxError("WORKSPACE_EXPIRED", "检查点已过保留期限")
	}
	if out.ProfileDigest != work.ProfileDigest {
		return out, work, sandboxError("WORKSPACE_PROFILE_MISMATCH", "检查点环境版本不兼容")
	}
	ids := make([]string, 0, len(out.Sources))
	for _, v := range out.Sources {
		ids = append(ids, v.AssetID)
	}
	current, e := r.sandboxSourcesTx(ctx, tx, work.Scope, ids)
	if e != nil || !reflect.DeepEqual(current, out.Sources) {
		return out, work, sandboxError("SANDBOX_SOURCE_REVOKED", "工作区的原始来源已改变，派生产物不可读取或恢复")
	}
	return out, work, nil
}
func (r *Repository) checkpointFilesTx(ctx context.Context, tx pgx.Tx, cp ExecutionCheckpoint) ([]sandbox.PythonContextFile, error) {
	rows, e := tx.Query(ctx, `SELECT slot,media_type,size,sha256,data FROM sandbox_execution_checkpoint_files WHERE checkpoint_id=$1 ORDER BY slot`, cp.ID)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	bySlot := map[string]sandbox.PythonContextFile{}
	for rows.Next() {
		var f sandbox.PythonContextFile
		var size int64
		if e = rows.Scan(&f.Slot, &f.MediaType, &size, &f.SHA256, &f.Data); e != nil {
			return nil, e
		}
		if size != int64(len(f.Data)) || f.SHA256 != sandbox.Sum(f.Data) || sandbox.ValidatePythonFile(sandbox.PythonOutputSpec{Slot: f.Slot, MediaType: f.MediaType}, f.Data) != nil {
			return nil, sandboxError("WORKSPACE_CHECKPOINT_INVALID", "检查点文件字节无法核对")
		}
		bySlot[f.Slot] = f
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	if len(bySlot) != len(cp.Files) {
		return nil, sandboxError("WORKSPACE_CHECKPOINT_INVALID", "检查点文件缺失或超出清单")
	}
	files := []sandbox.PythonContextFile{}
	for _, meta := range cp.Files {
		f, ok := bySlot[meta.Slot]
		if !ok || f.MediaType != meta.MediaType || f.SHA256 != meta.SHA256 || int64(len(f.Data)) != meta.Size {
			return nil, sandboxError("WORKSPACE_CHECKPOINT_INVALID", "检查点文件与清单不一致")
		}
		files = append(files, f)
	}
	return files, nil
}
func (r *Repository) CreateExecutionWorkspace(ctx context.Context, scope Scope, in CreateExecutionWorkspaceRequest, profile string) (ExecutionWorkspace, error) {
	if !validWorkspaceCreate(in) || !domain.ValidSHA256(profile) {
		return ExecutionWorkspace{}, sandboxError("WORKSPACE_INPUT_INVALID", "请填写项目、名称及已配置的执行环境")
	}
	scope.ProjectID, scope.BranchID = in.ProjectID, in.BranchID
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return ExecutionWorkspace{}, e
	}
	defer tx.Rollback(ctx)
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return ExecutionWorkspace{}, e
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return ExecutionWorkspace{}, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "execution-workspace:"+in.ID); e != nil {
		return ExecutionWorkspace{}, e
	}
	old, e := r.executionWorkspaceTx(ctx, tx, scope, in.ID, false)
	if e == nil {
		if old.Name != in.Name || old.ProfileDigest != profile {
			return old, sandboxError("IDEMPOTENCY_CONFLICT", "工作区编号已绑定另一请求")
		}
		return old, tx.Commit(ctx)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return old, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO sandbox_execution_workspaces(id,workspace_id,actor_id,project_id,branch_id,name,profile_digest) VALUES($1,$2,$3,$4,$5,$6,$7)`, in.ID, scope.WorkspaceID, scope.ActorID, scope.ProjectID, scope.BranchID, in.Name, profile); e != nil {
		return old, e
	}
	out, e := r.executionWorkspaceTx(ctx, tx, scope, in.ID, false)
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (r *Repository) ReadExecutionWorkspace(ctx context.Context, scope Scope, id string) (ExecutionWorkspace, error) {
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return ExecutionWorkspace{}, e
	}
	defer tx.Rollback(ctx)
	v, e := r.executionWorkspaceTx(ctx, tx, scope, id, false)
	if e != nil {
		return v, e
	}
	return v, tx.Commit(ctx)
}
func (r *Repository) ListExecutionWorkspaces(ctx context.Context, scope Scope) ([]ExecutionWorkspace, error) {
	if !personalID(scope.ProjectID) || !personalID(scope.BranchID) {
		return nil, sandboxError("WORKSPACE_INPUT_INVALID", "请先选择项目与分支")
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return nil, e
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return nil, e
	}
	rows, e := tx.Query(ctx, `SELECT `+executionWorkspaceColumns+` FROM sandbox_execution_workspaces WHERE workspace_id=$1 AND actor_id=$2 AND project_id=$3 AND branch_id=$4 AND expires_at>now() ORDER BY created_at DESC,id LIMIT 50`, scope.WorkspaceID, scope.ActorID, scope.ProjectID, scope.BranchID)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []ExecutionWorkspace{}
	for rows.Next() {
		v, e := scanExecutionWorkspace(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	rows.Close()
	return out, tx.Commit(ctx)
}
func workspaceCommandTx(ctx context.Context, tx pgx.Tx, workspace, id, kind string, in any) ([]byte, bool, error) {
	var owner, oldKind, hash string
	var raw []byte
	e := tx.QueryRow(ctx, `SELECT execution_workspace_id::text,kind,request_hash,response FROM sandbox_execution_workspace_commands WHERE id=$1`, id).Scan(&owner, &oldKind, &hash, &raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if e != nil {
		return nil, false, e
	}
	if owner != workspace || oldKind != kind || hash != sandbox.Sum(marshal(in)) {
		return nil, false, sandboxError("IDEMPOTENCY_CONFLICT", "原工作区操作编号已绑定其它内容")
	}
	return raw, true, nil
}
func saveWorkspaceCommandTx(ctx context.Context, tx pgx.Tx, workspace, id, kind string, in, out any) error {
	_, e := tx.Exec(ctx, `INSERT INTO sandbox_execution_workspace_commands(id,execution_workspace_id,kind,request_hash,response) VALUES($1,$2,$3,$4,$5)`, id, workspace, kind, sandbox.Sum(marshal(in)), marshal(out))
	return e
}
func (r *Repository) AcquireExecutionWorkspaceLease(ctx context.Context, scope Scope, id string, in ExecutionWorkspaceLeaseRequest) (ExecutionWorkspace, error) {
	if !personalID(in.ID) || !personalID(in.OwnerID) || in.ExpectedRevision < 1 || in.ExpectedEpoch < 0 {
		return ExecutionWorkspace{}, sandboxError("WORKSPACE_INPUT_INVALID", "租约需固定原拥有者与版本")
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return ExecutionWorkspace{}, e
	}
	defer tx.Rollback(ctx)
	if e = r.CheckCollaborationChildAdmissionTx(ctx, tx, scope, in.OwnerID); e != nil {
		return ExecutionWorkspace{}, e
	}
	v, e := r.executionWorkspaceTx(ctx, tx, scope, id, true)
	if e != nil {
		return v, e
	}
	if raw, ok, err := workspaceCommandTx(ctx, tx, id, in.ID, "lease", in); err != nil {
		return v, err
	} else if ok {
		if json.Unmarshal(raw, &v) != nil {
			return v, sandboxError("WORKSPACE_CHECKPOINT_INVALID", "原租约回执损坏")
		}
		return v, tx.Commit(ctx)
	}
	if v.Revision != in.ExpectedRevision || v.LeaseEpoch != in.ExpectedEpoch {
		return v, sandboxError("WORKSPACE_REVISION_CONFLICT", "工作区已变化，请读取原版本")
	}
	if v.LeaseExpiresAt != nil && v.LeaseExpiresAt.After(time.Now()) && v.LeaseOwner != in.OwnerID {
		// An explicit successful checkpoint closes that writer's file work.
		// A new owner may then acquire a new epoch without waiting five minutes;
		// an uncommitted or in-flight writer keeps its full lease protection.
		committed := false
		if v.ActiveCheckpointID != "" {
			// Restore can intentionally point to an older writer's base. The
			// current owner still closed its own work with a successful save.
			var committedID string
			err := tx.QueryRow(ctx, `SELECT id::text FROM sandbox_execution_checkpoints WHERE execution_workspace_id=$1 AND source_run_id=$2`, id, v.LeaseOwner).Scan(&committedID)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return v, err
			}
			if err == nil {
				cp, _, readErr := r.executionCheckpointTx(ctx, tx, scope, id, committedID)
				if readErr != nil {
					return v, readErr
				}
				if _, readErr = r.checkpointFilesTx(ctx, tx, cp); readErr != nil {
					return v, readErr
				}
				if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_runs r JOIN sandbox_inspections i ON i.run_id=r.id WHERE r.id=$1 AND r.state=$2 AND i.state='succeeded' AND i.purpose=$3)`, v.LeaseOwner, Succeeded, SandboxPythonPurpose).Scan(&committed); err != nil {
					return v, err
				}
			}
		}
		if !committed {
			return v, sandboxError("WORKSPACE_LEASE_BUSY", "另一原任务仍拥有工作区租约")
		}
	}
	if _, e = tx.Exec(ctx, `UPDATE sandbox_execution_workspaces SET revision=revision+1,lease_epoch=lease_epoch+1,lease_owner=$2,lease_expires_at=clock_timestamp()+interval '300 seconds' WHERE id=$1`, id, in.OwnerID); e != nil {
		return v, e
	}
	v, e = r.executionWorkspaceTx(ctx, tx, scope, id, false)
	if e != nil {
		return v, e
	}
	if e = saveWorkspaceCommandTx(ctx, tx, id, in.ID, "lease", in, v); e != nil {
		return v, e
	}
	return v, tx.Commit(ctx)
}
func workspaceLease(v ExecutionWorkspace, owner string, epoch, revision int64) error {
	if v.LeaseEpoch != epoch || v.Revision != revision || v.LeaseOwner != owner || v.LeaseExpiresAt == nil || !v.LeaseExpiresAt.After(time.Now()) {
		return sandboxError("WORKSPACE_LEASE_STALE", "工作区原租约或版本已失效，不能发送或发布")
	}
	return nil
}
func (r *Repository) ReadExecutionCheckpoint(ctx context.Context, scope Scope, workspaceID, checkpointID string) (ExecutionCheckpoint, error) {
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return ExecutionCheckpoint{}, e
	}
	defer tx.Rollback(ctx)
	cp, _, e := r.executionCheckpointTx(ctx, tx, scope, workspaceID, checkpointID)
	if e != nil {
		return cp, e
	}
	if _, e = r.checkpointFilesTx(ctx, tx, cp); e != nil {
		return cp, e
	}
	return cp, tx.Commit(ctx)
}
func (r *Repository) ExecutionCheckpointFiles(ctx context.Context, scope Scope, workspaceID, checkpointID string) ([]sandbox.PythonContextFile, error) {
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	cp, _, e := r.executionCheckpointTx(ctx, tx, scope, workspaceID, checkpointID)
	if e != nil {
		return nil, e
	}
	out, e := r.checkpointFilesTx(ctx, tx, cp)
	if e != nil {
		return nil, e
	}
	return out, tx.Commit(ctx)
}
func (r *Repository) ListExecutionCheckpoints(ctx context.Context, scope Scope, workspaceID string) ([]ExecutionCheckpoint, error) {
	if _, e := r.ReadExecutionWorkspace(ctx, scope, workspaceID); e != nil {
		return nil, e
	}
	rows, e := r.Pool.Query(ctx, `SELECT id::text FROM sandbox_execution_checkpoints WHERE execution_workspace_id=$1 ORDER BY created_at DESC,id LIMIT 10`, workspaceID)
	if e != nil {
		return nil, e
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			rows.Close()
			return nil, e
		}
		ids = append(ids, id)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	out := []ExecutionCheckpoint{}
	for _, id := range ids {
		cp, e := r.ReadExecutionCheckpoint(ctx, scope, workspaceID, id)
		if e != nil {
			return nil, e
		}
		out = append(out, cp)
	}
	return out, nil
}
func (r *Repository) SaveExecutionCheckpoint(ctx context.Context, scope Scope, workspaceID string, in SaveExecutionCheckpointRequest, profile string) (ExecutionCheckpoint, error) {
	var cp ExecutionCheckpoint
	if !personalID(in.ID) || !personalID(in.RunID) || in.ExpectedRevision < 1 || in.LeaseEpoch < 1 || !domain.ValidSHA256(profile) {
		return cp, sandboxError("WORKSPACE_INPUT_INVALID", "保存检查点需原Run、租约和版本")
	}
	run, e := r.Get(ctx, in.RunID)
	if e != nil {
		return cp, e
	}
	if run.Scope.WorkspaceID != scope.WorkspaceID || run.Scope.ActorID != scope.ActorID || (scope.ProjectID != "" && scope.ProjectID != run.Scope.ProjectID) || (scope.BranchID != "" && scope.BranchID != run.Scope.BranchID) {
		return cp, pgx.ErrNoRows
	}
	scope = run.Scope
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return cp, e
	}
	defer tx.Rollback(ctx)
	current, e := r.sandboxFenceTx(ctx, tx, run)
	if e != nil {
		return cp, e
	}
	if current.State != Succeeded || !validSandboxPythonBinding(current.SandboxInspection) {
		return cp, sandboxError("WORKSPACE_RUN_NOT_COMPLETE", "只有已独立验证完成的原Python任务可保存")
	}
	work, e := r.executionWorkspaceTx(ctx, tx, scope, workspaceID, true)
	if e != nil {
		return cp, e
	}
	if raw, ok, err := workspaceCommandTx(ctx, tx, workspaceID, in.ID, "checkpoint", in); err != nil {
		return cp, err
	} else if ok {
		if json.Unmarshal(raw, &cp) != nil {
			return cp, sandboxError("WORKSPACE_CHECKPOINT_INVALID", "原保存回执损坏")
		}
		cp, _, e = r.executionCheckpointTx(ctx, tx, scope, workspaceID, cp.ID)
		if e != nil {
			return cp, e
		}
		if _, e = r.checkpointFilesTx(ctx, tx, cp); e != nil {
			return cp, e
		}
		return cp, tx.Commit(ctx)
	}
	if e = workspaceLease(work, in.RunID, in.LeaseEpoch, in.ExpectedRevision); e != nil {
		return cp, e
	}
	if work.ProfileDigest != profile || current.SandboxInspection.Python.ProfileDigest != profile {
		return cp, sandboxError("WORKSPACE_PROFILE_MISMATCH", "原执行与工作区环境不兼容")
	}
	parent := ""
	if b := current.SandboxInspection.Python.Workspace; b != nil {
		if b.ID != workspaceID || b.CheckpointID != work.ActiveCheckpointID || b.LeaseEpoch != in.LeaseEpoch || b.OwnerID != in.RunID || b.ExpectedRevision != in.ExpectedRevision {
			return cp, sandboxError("WORKSPACE_REVISION_CONFLICT", "执行所用工作区不是当前原版本")
		}
		parent = b.CheckpointID
	} else if work.ActiveCheckpointID != "" {
		return cp, sandboxError("WORKSPACE_REVISION_CONFLICT", "后续检查点必须来自当前只读base执行")
	}
	var count int
	if e = tx.QueryRow(ctx, `SELECT count(*) FROM sandbox_execution_checkpoints WHERE execution_workspace_id=$1`, workspaceID).Scan(&count); e != nil {
		return cp, e
	}
	if count >= ExecutionWorkspaceMaxCheckpoints {
		return cp, sandboxError("WORKSPACE_LIMIT_REACHED", "工作区已保存十个检查点，请新建工作区")
	}
	var state, digest, execHash string
	if e = tx.QueryRow(ctx, `SELECT state,profile_digest,exec_hash FROM sandbox_inspections WHERE run_id=$1`, in.RunID).Scan(&state, &digest, &execHash); e != nil {
		return cp, e
	}
	if state != "succeeded" || digest != profile || !domain.ValidSHA256(execHash) {
		return cp, sandboxError("WORKSPACE_RUN_NOT_COMPLETE", "原环境尚未有可信完成证明")
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	cp = ExecutionCheckpoint{SchemaVersion: 1, ID: in.ID, WorkspaceID: workspaceID, ParentCheckpointID: parent, ProfileDigest: profile, SourceRunID: in.RunID, SourceOperationID: current.SandboxInspection.OperationID, CodeSHA256: current.SandboxInspection.Python.CodeSHA256, Sources: append([]SandboxSource{}, current.SandboxInspection.Sources...), Files: []ExecutionWorkspaceFile{}, CreatedAt: now, ExpiresAt: work.ExpiresAt}
	specs := append([]sandbox.PythonOutputSpec{}, current.SandboxInspection.Python.Outputs...)
	sort.Slice(specs, func(i, j int) bool { return specs[i].Slot < specs[j].Slot })
	files := []sandbox.PythonContextFile{}
	for _, spec := range specs {
		var f sandbox.PythonContextFile
		var size int64
		var proof []byte
		if e = tx.QueryRow(ctx, `SELECT output_slot,media_type,size,sha256,data,verification FROM sandbox_artifacts WHERE run_id=$1 AND output_slot=$2`, in.RunID, spec.Slot).Scan(&f.Slot, &f.MediaType, &size, &f.SHA256, &f.Data, &proof); e != nil {
			return cp, e
		}
		var verification struct {
			OperationID       string `json:"operationId"`
			RequestHash       string `json:"requestHash"`
			ProfileDigest     string `json:"profileDigest"`
			Sealed            bool   `json:"sealed"`
			TerminationProven bool   `json:"terminationProven"`
			SHA256            string `json:"sha256"`
		}
		if json.Unmarshal(proof, &verification) != nil || !verification.Sealed || !verification.TerminationProven || verification.OperationID != cp.SourceOperationID || verification.RequestHash != execHash || verification.ProfileDigest != profile || verification.SHA256 != f.SHA256 || f.MediaType != spec.MediaType || size != int64(len(f.Data)) || f.SHA256 != sandbox.Sum(f.Data) || sandbox.ValidatePythonFile(spec, f.Data) != nil {
			return cp, sandboxError("WORKSPACE_CHECKPOINT_INVALID", "原产物的终止、封存或字节证明无效")
		}
		cp.Files = append(cp.Files, ExecutionWorkspaceFile{Slot: f.Slot, MediaType: f.MediaType, Size: size, SHA256: f.SHA256})
		files = append(files, f)
	}
	cp.SHA256 = checkpointDigest(cp)
	if !validCheckpointShape(cp) {
		return cp, sandboxError("WORKSPACE_CHECKPOINT_INVALID", "检查点清单无效")
	}
	if _, e = tx.Exec(ctx, `INSERT INTO sandbox_execution_checkpoints(id,execution_workspace_id,source_run_id,manifest,sha256,expires_at) VALUES($1,$2,$3,$4,$5,$6)`, cp.ID, workspaceID, in.RunID, marshal(cp), cp.SHA256, cp.ExpiresAt); e != nil {
		return cp, e
	}
	for _, f := range files {
		if _, e = tx.Exec(ctx, `INSERT INTO sandbox_execution_checkpoint_files(checkpoint_id,slot,media_type,size,sha256,data) VALUES($1,$2,$3,$4,$5,$6)`, cp.ID, f.Slot, f.MediaType, len(f.Data), f.SHA256, f.Data); e != nil {
			return cp, e
		}
	}
	if _, e = tx.Exec(ctx, `UPDATE sandbox_execution_workspaces SET active_checkpoint_id=$2,revision=revision+1 WHERE id=$1`, workspaceID, cp.ID); e != nil {
		return cp, e
	}
	if e = saveWorkspaceCommandTx(ctx, tx, workspaceID, in.ID, "checkpoint", in, cp); e != nil {
		return cp, e
	}
	return cp, tx.Commit(ctx)
}
func (r *Repository) RestoreExecutionCheckpoint(ctx context.Context, scope Scope, workspaceID string, in RestoreExecutionCheckpointRequest, profile string) (ExecutionWorkspace, error) {
	if !personalID(in.ID) || !personalID(in.OwnerID) || in.LeaseEpoch < 1 || in.ExpectedRevision < 1 {
		return ExecutionWorkspace{}, sandboxError("WORKSPACE_INPUT_INVALID", "恢复需固定检查点、租约和版本")
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return ExecutionWorkspace{}, e
	}
	defer tx.Rollback(ctx)
	cp, work, e := r.executionCheckpointTx(ctx, tx, scope, workspaceID, in.CheckpointID)
	if e != nil {
		return work, e
	}
	if _, e = r.checkpointFilesTx(ctx, tx, cp); e != nil {
		return work, e
	}
	work, e = r.executionWorkspaceTx(ctx, tx, scope, workspaceID, true)
	if e != nil {
		return work, e
	}
	if raw, ok, err := workspaceCommandTx(ctx, tx, workspaceID, in.ID, "restore", in); err != nil {
		return work, err
	} else if ok {
		if json.Unmarshal(raw, &work) != nil {
			return work, sandboxError("WORKSPACE_CHECKPOINT_INVALID", "原恢复回执损坏")
		}
		return work, tx.Commit(ctx)
	}
	if cp.ProfileDigest != profile {
		return work, sandboxError("WORKSPACE_PROFILE_MISMATCH", "该检查点环境当前不可用")
	}
	if e = workspaceLease(work, in.OwnerID, in.LeaseEpoch, in.ExpectedRevision); e != nil {
		return work, e
	}
	if _, e = tx.Exec(ctx, `UPDATE sandbox_execution_workspaces SET active_checkpoint_id=$2,revision=revision+1 WHERE id=$1`, workspaceID, cp.ID); e != nil {
		return work, e
	}
	work, e = r.executionWorkspaceTx(ctx, tx, scope, workspaceID, false)
	if e != nil {
		return work, e
	}
	if e = saveWorkspaceCommandTx(ctx, tx, workspaceID, in.ID, "restore", in, work); e != nil {
		return work, e
	}
	return work, tx.Commit(ctx)
}

// Expiry removes payload bytes without fabricating a new task or execution.
// The immutable manifest and original operation identities remain auditable.
func (r *Repository) CollectExpiredExecutionCheckpointFiles(ctx context.Context) (int64, error) {
	tag, e := r.Pool.Exec(ctx, `DELETE FROM sandbox_execution_checkpoint_files f USING sandbox_execution_checkpoints c WHERE f.checkpoint_id=c.id AND c.expires_at<=clock_timestamp()`)
	return tag.RowsAffected(), e
}

// ReadExecutionWorkspaceCommand recovers a durable original command receipt.
// Absence is never converted into permission to replay a different effect.
func (r *Repository) ReadExecutionWorkspaceCommand(ctx context.Context, scope Scope, workspaceID, commandID string) (ExecutionWorkspaceCommand, error) {
	var out ExecutionWorkspaceCommand
	if !personalID(commandID) {
		return out, sandboxError("WORKSPACE_INPUT_INVALID", "操作编号无效")
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, e = r.executionWorkspaceTx(ctx, tx, scope, workspaceID, false); e != nil {
		return out, e
	}
	e = tx.QueryRow(ctx, `SELECT id::text,kind,request_hash,response,created_at FROM sandbox_execution_workspace_commands WHERE execution_workspace_id=$1 AND id=$2`, workspaceID, commandID).Scan(&out.ID, &out.Kind, &out.RequestHash, &out.Response, &out.CreatedAt)
	if e != nil {
		return out, e
	}
	checkpointID := ""
	if out.Kind == "checkpoint" {
		var cp ExecutionCheckpoint
		if json.Unmarshal(out.Response, &cp) != nil {
			return out, sandboxError("WORKSPACE_CHECKPOINT_INVALID", "原操作回执损坏")
		}
		checkpointID = cp.ID
	} else {
		var work ExecutionWorkspace
		if json.Unmarshal(out.Response, &work) != nil {
			return out, sandboxError("WORKSPACE_CHECKPOINT_INVALID", "原操作回执损坏")
		}
		checkpointID = work.ActiveCheckpointID
	}
	if checkpointID != "" {
		cp, _, err := r.executionCheckpointTx(ctx, tx, scope, workspaceID, checkpointID)
		if err != nil {
			return out, err
		}
		if _, err = r.checkpointFilesTx(ctx, tx, cp); err != nil {
			return out, err
		}
	}
	return out, tx.Commit(ctx)
}
