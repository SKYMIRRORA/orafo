package harness

import (
	"context"
	"reflect"

	"github.com/jackc/pgx/v5"
	"orafo/internal/sandbox"
)

func workspaceRequestMatchesBinding(in, frozen *SandboxWorkspaceBinding) bool {
	if in == nil || frozen == nil {
		return in == nil && frozen == nil
	}
	return in.ID == frozen.ID && in.CheckpointID == frozen.CheckpointID && in.ExpectedRevision == frozen.ExpectedRevision && in.LeaseEpoch == frozen.LeaseEpoch && in.OwnerID == frozen.OwnerID && (in.CheckpointSHA256 == "" || in.CheckpointSHA256 == frozen.CheckpointSHA256) && (in.ProfileDigest == "" || in.ProfileDigest == frozen.ProfileDigest)
}

func (r *Repository) freezeWorkspaceContextTx(ctx context.Context, tx pgx.Tx, scope Scope, in SandboxPythonRequest, sources []SandboxSource, profile string) (*SandboxWorkspaceBinding, error) {
	if in.Workspace == nil {
		return nil, nil
	}
	b := *in.Workspace
	work, e := r.executionWorkspaceTx(ctx, tx, scope, b.ID, true)
	if e != nil {
		return nil, e
	}
	if e = workspaceLease(work, in.ID, b.LeaseEpoch, b.ExpectedRevision); e != nil {
		return nil, e
	}
	if work.ProfileDigest != profile || (b.ProfileDigest != "" && b.ProfileDigest != profile) {
		return nil, sandboxError("WORKSPACE_PROFILE_MISMATCH", "工作区与执行环境版本不兼容")
	}
	if work.ActiveCheckpointID != b.CheckpointID {
		return nil, sandboxError("WORKSPACE_REVISION_CONFLICT", "请使用当前工作区的原检查点")
	}
	b.ProfileDigest = profile
	if b.CheckpointID == "" {
		if b.CheckpointSHA256 != "" {
			return nil, sandboxError("WORKSPACE_CHECKPOINT_INVALID", "空工作区不能绑定检查点摘要")
		}
		return &b, nil
	}
	cp, _, e := r.executionCheckpointTx(ctx, tx, scope, b.ID, b.CheckpointID)
	if e != nil {
		return nil, e
	}
	if _, e = r.checkpointFilesTx(ctx, tx, cp); e != nil {
		return nil, e
	}
	if b.CheckpointSHA256 != "" && b.CheckpointSHA256 != cp.SHA256 {
		return nil, sandboxError("WORKSPACE_CHECKPOINT_INVALID", "检查点摘要已改变")
	}
	// Every transitive source is visible in, and pinned by, the new Run. Context
	// files cannot turn revoked upstream bytes into an independent new source.
	for _, old := range cp.Sources {
		found := false
		for _, current := range sources {
			if current.AssetID == old.AssetID {
				found = reflect.DeepEqual(old, current)
				break
			}
		}
		if !found {
			return nil, sandboxError("WORKSPACE_SOURCE_REQUIRED", "新任务必须显式保留检查点的全部原素材与版本")
		}
	}
	b.CheckpointSHA256 = cp.SHA256
	return &b, nil
}

func workspaceBinding(run Run) *SandboxWorkspaceBinding {
	if run.SandboxInspection == nil || run.SandboxInspection.Python == nil {
		return nil
	}
	return run.SandboxInspection.Python.Workspace
}

// Reads retain original Run identity after a lease moves to a later writer.
// They still fail closed if the immutable base expires or is modified/revoked.
func (r *Repository) workspaceReadFenceTx(ctx context.Context, tx pgx.Tx, run Run) error {
	b := workspaceBinding(run)
	if b == nil {
		return nil
	}
	work, e := r.executionWorkspaceTx(ctx, tx, run.Scope, b.ID, false)
	if e != nil {
		return sandboxError("SANDBOX_SOURCE_REVOKED", "原工作区已不可读取")
	}
	if work.ProfileDigest != b.ProfileDigest || b.OwnerID != run.ID {
		return sandboxError("SANDBOX_SOURCE_REVOKED", "原工作区绑定已改变")
	}
	if b.CheckpointID == "" {
		return nil
	}
	cp, _, e := r.executionCheckpointTx(ctx, tx, run.Scope, b.ID, b.CheckpointID)
	if e != nil {
		return sandboxError("SANDBOX_SOURCE_REVOKED", "原工作区检查点已不可读取")
	}
	if cp.SHA256 != b.CheckpointSHA256 {
		return sandboxError("SANDBOX_SOURCE_REVOKED", "原工作区检查点摘要无法核对")
	}
	if _, e = r.checkpointFilesTx(ctx, tx, cp); e != nil {
		return sandboxError("SANDBOX_SOURCE_REVOKED", "原工作区文件无法核对")
	}
	return nil
}

func (r *Repository) workspaceWriteFenceTx(ctx context.Context, tx pgx.Tx, run Run) error {
	b := workspaceBinding(run)
	if b == nil {
		return nil
	}
	work, e := r.executionWorkspaceTx(ctx, tx, run.Scope, b.ID, true)
	if e != nil {
		return e
	}
	if e = workspaceLease(work, run.ID, b.LeaseEpoch, b.ExpectedRevision); e != nil {
		return e
	}
	if work.ActiveCheckpointID != b.CheckpointID || work.ProfileDigest != b.ProfileDigest {
		return sandboxError("WORKSPACE_REVISION_CONFLICT", "当前工作区版本与原任务不同")
	}
	return nil
}

// WorkspaceContextForRun returns independently checked bytes for the original
// immutable Run base. Admission/send/publication perform separate lease checks.
func (r *Repository) WorkspaceContextForRun(ctx context.Context, run Run) ([]sandbox.PythonContextFile, error) {
	b := workspaceBinding(run)
	if b == nil {
		return nil, nil
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	if e = r.workspaceReadFenceTx(ctx, tx, run); e != nil {
		return nil, e
	}
	if b.CheckpointID == "" {
		return nil, tx.Commit(ctx)
	}
	cp, _, e := r.executionCheckpointTx(ctx, tx, run.Scope, b.ID, b.CheckpointID)
	if e != nil {
		return nil, e
	}
	files, e := r.checkpointFilesTx(ctx, tx, cp)
	if e != nil {
		return nil, e
	}
	return files, tx.Commit(ctx)
}
