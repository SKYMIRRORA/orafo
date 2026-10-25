package harness

import (
	"context"
	"reflect"
)

// Only a newly owned attempt reaches this gate. Receipt/retrieval paths return
// earlier and must never be reclassified as an unsent request after a stop.
func (a *Activities) guardCollaborationProvider(ctx context.Context, run Run, attempt Attempt) error {
	if err := a.guard(ctx, run); err != nil {
		return err
	}
	// Repeat configuration/price/checkpoint/history checks against current
	// evidence, comparing the saved render rather than replacing the request.
	render, err := a.compileCollaboration(ctx, run, attempt.Step)
	if err != nil {
		return err
	}
	if render.Hash != attempt.Render.Hash {
		return collaborationError("COLLABORATION_BINDING_INVALID", "原协作上下文或工具回执已有变化，未发送旧请求")
	}
	// CheckCheckpoint may itself wait. Parent/task/control/source authority is
	// checked after that wait, in one short transaction with the normal lock
	// order. No transaction remains open across the provider request.
	return a.Repo.checkCollaborationProviderDispatch(ctx, run)
}

func (r *Repository) checkCollaborationProviderDispatch(ctx context.Context, run Run) error {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if !isCollaborationRun(run) {
		return collaborationError("COLLABORATION_BINDING_INVALID", "缺少原协作身份")
	}
	if _, err = lockProduction(ctx, tx, run.ProductionDomain.InvocationID); err != nil {
		return err
	}
	live, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR SHARE`, run.ID))
	if err != nil {
		return err
	}
	if live.Control != "" || live.State.Terminal() || live.State == Paused || live.State == Pausing || live.State == CancelRequested {
		return collaborationError("COLLABORATION_CONTROL_PENDING", "原运行已暂停或停止，不派发新请求")
	}
	if !isCollaborationRun(live) || !reflect.DeepEqual(live.Scope, run.Scope) || !reflect.DeepEqual(live.ProductionDomain, run.ProductionDomain) || live.ProductionTaskID != run.ProductionTaskID || live.ProductionGeneration != run.ProductionGeneration || live.PlanRevision != run.PlanRevision || live.Modality != run.Modality || live.Mode != run.Mode || live.Goal != run.Goal || live.Budget != run.Budget || !reflect.DeepEqual(live.Prompt, run.Prompt) {
		return collaborationError("COLLABORATION_BINDING_INVALID", "计费预留后原协作身份或冻结输入已变，不能替换派发")
	}
	return r.checkCollaborationRunTx(ctx, tx, live)
}
