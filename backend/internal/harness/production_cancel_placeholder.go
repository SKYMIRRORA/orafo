package harness

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// settleCancelledProductionPlaceholder runs only under the plan's Production
// lock, then the current Run lock (the same order as invocation admission).
// It proves absence of registered external attempts, not absence of historical
// Temporal workflows. A delayed workflow will observe a terminal Run; a worker
// which already registered an Attempt is deliberately outside this repair.
//
// HA-03 state machine (see docs/ops/production-cancel-placeholder.md):
//   cancelled+control=cancel + never registered Attempt → settle event + Run Cancelled
//   otherwise → silent nil (NOT "full cancel succeeded")
// Callers must not treat a nil return as proof that external work was killed.
// historicalWorkflowAbsenceProven remains false; this is not cancel orchestration.
func settleCancelledProductionPlaceholder(ctx context.Context, tx pgx.Tx, p ProductionPlan, expected ProductionTask, active bool) error {
	if active || expected.State != "cancelled" || expected.Control != "cancel" {
		return nil
	}
	t, e := scanProductionTask(tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE id=$1 AND plan_id=$2 FOR UPDATE`, expected.ID, p.ID))
	if e != nil {
		return e
	}
	if t.State != "cancelled" || t.Control != "cancel" || t.RunID != expected.RunID || t.Generation != expected.Generation {
		return nil
	}
	run, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, t.RunID))
	if e != nil {
		return e
	}
	if run.State != Queued || run.Control != "cancel" || run.Step != 0 || run.ProductionTaskID != t.ID || run.ProductionGeneration != t.Generation ||
		run.Scope.WorkspaceID != p.Scope.WorkspaceID || run.Scope.ProjectID != p.Scope.ProjectID || run.Scope.BranchID != p.Scope.BranchID || run.Scope.ActorID != p.Scope.ActorID ||
		len(run.Scope.ObjectIDs) != 1 || run.Scope.ObjectIDs[0] != t.Spec.TargetObjectID || len(run.Result.ArtifactRefs) != 0 {
		return nil
	}
	var bound, occupied bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_task_runs tr JOIN runtime_runs r ON r.id=tr.run_id WHERE tr.task_id=$1 AND tr.generation=$2 AND tr.run_id=$3 AND tr.plan_revision=$4 AND tr.spec=$5::jsonb AND r.workspace_id=$6 AND r.project_id=$7 AND r.actor_id=$8)`, t.ID, t.Generation, run.ID, run.PlanRevision, marshal(t.Spec), p.Scope.WorkspaceID, p.Scope.ProjectID, p.Scope.ActorID).Scan(&bound); e != nil || !bound {
		return e
	}
	if e = tx.QueryRow(ctx, `SELECT
	 EXISTS(SELECT 1 FROM runtime_attempts WHERE run_id=$1) OR
	 EXISTS(SELECT 1 FROM runtime_budget WHERE run_id=$1) OR
	 EXISTS(SELECT 1 FROM runtime_checkpoints WHERE run_id=$1) OR
	 EXISTS(SELECT 1 FROM production_artifacts WHERE run_id=$1 OR (task_id=$2 AND generation=$3)) OR
	 EXISTS(SELECT 1 FROM runtime_outbox WHERE run_id=$1 AND kind='start') OR
	 EXISTS(SELECT 1 FROM production_outbox WHERE kind='start' AND workflow_id IN ($4,$5))`, run.ID, t.ID, t.Generation, "orafo-production-task-"+run.ID, "orafo-run-"+run.ID).Scan(&occupied); e != nil || occupied {
		return e
	}
	// The applied original cancel receipt must bind this exact generation. Flags
	// alone (or a received/rejected request) are not evidence of user intent.
	var messageID string
	e = tx.QueryRow(ctx, `SELECT message_id FROM production_inputs WHERE plan_id=$1 AND kind='cancel' AND receipt='applied' AND applied_at IS NOT NULL AND targets @> $2::jsonb AND result->'taskResults' @> $3::jsonb ORDER BY applied_at DESC,message_id LIMIT 1`, p.ID, marshal([]string{t.ID}), marshal([]any{map[string]any{"taskId": t.ID, "generation": t.Generation, "runId": run.ID, "state": "cancelled"}})).Scan(&messageID)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	if e = productionRunState(ctx, tx, run.ID, Cancelled, "取消已生效，未登记任何外部尝试；保留原输入与执行历史"); e != nil {
		return e
	}
	return appendEvent(ctx, tx, run.ID, "production.cancel_placeholder_settled", map[string]any{"planId": p.ID, "taskId": t.ID, "generation": t.Generation, "runId": run.ID, "cancelMessageId": messageID, "noRegisteredExternalAttempts": true, "historicalWorkflowAbsenceProven": false})
}
