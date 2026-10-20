package harness

import (
	"context"
	"github.com/jackc/pgx/v5"
)

// Runs inside the existing Production reconciliation transaction and lock.
// No dispatch is returned. A previously authorized stop may settle even after
// its author loses editing rights; this grants no read or new-write authority.
func (a *Activities) reconcileStoryMethodEndingTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionTickInput, lifecycle string) (ProductionTick, error) {
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	if lifecycle == "ended" {
		out.Done = true
		out.Reason = "本次制作已结束，已有成果和原记录保留"
		return out, tx.Commit(ctx)
	}
	var message, reason string
	if e := tx.QueryRow(ctx, `SELECT message_id::text,receipt#>>'{request,reason}' FROM story_method_endings WHERE invocation_id=$1 AND state='accepted'`, p.ID).Scan(&message, &reason); e != nil {
		return out, e
	}
	if e := storyEndingCancelChildrenTx(ctx, tx, p, message, reason); e != nil {
		return out, e
	}
	active := map[string]bool{}
	for _, id := range in.ActiveRuns {
		active[id] = true
	}
	rows, e := tx.Query(ctx, `SELECT id::text,item_id::text,generation,run_id FROM story_method_operations WHERE invocation_id=$1 AND run_id IS NOT NULL AND state IN ('prepared','running','unknown') ORDER BY run_id`, p.ID)
	if e != nil {
		return out, e
	}
	pending := []ProductionDispatch{}
	for rows.Next() {
		d := ProductionDispatch{ExecutionKind: "creative-run", Domain: &ProductionDomainDispatchV1{SchemaVersion: 1, Kind: "story-short-v1", InvocationID: p.ID}}
		if e = rows.Scan(&d.Domain.OperationID, &d.TaskID, &d.Generation, &d.RunID); e != nil {
			rows.Close()
			return out, e
		}
		d.Domain.ItemID = d.TaskID
		pending = append(pending, d)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	for _, d := range pending {
		if active[d.RunID] {
			continue
		}
		run, e := applyRuntimeInputsTx(ctx, tx, d.RunID)
		if e != nil {
			return out, e
		}
		unknown, e := invocationUnresolved(ctx, tx, run.ID)
		if e != nil {
			return out, e
		}
		// With no active child and no dispatched outcome left unresolved, the
		// original local continuation can stop. Actual spent usage is still retained.
		if !run.State.Terminal() && !unknown {
			if e = productionRunState(ctx, tx, run.ID, Cancelled, "本次制作结束，原已返回结果与实际用量保留"); e != nil {
				return out, e
			}
			run.State = Cancelled
		}
		if _, e = a.settleStoryMethodRunTx(ctx, tx, p, d, false); e != nil {
			return out, e
		}
	}
	var pendingOps, unresolved, budgetPending, received int
	if e = tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM story_method_operations WHERE invocation_id=$1 AND state IN ('prepared','running','unknown')),(SELECT count(*) FROM runtime_attempts a JOIN story_method_operations o ON o.run_id=a.run_id WHERE o.invocation_id=$1 AND a.status IN('dispatching','accepted_pending','unknown_outcome')),(SELECT count(*) FROM story_method_budget_allocations WHERE invocation_id=$1 AND state IN('reserved','unknown')),(SELECT count(*) FROM story_method_actions WHERE invocation_id=$1 AND state='received')`, p.ID).Scan(&pendingOps, &unresolved, &budgetPending, &received); e != nil {
		return out, e
	}
	out.Reason = "结束请求已受理；原活动或外部结果仍需核对，不会继续派发"
	if pendingOps == 0 && unresolved == 0 && budgetPending == 0 && received == 0 && len(in.ActiveRuns) == 0 {
		if _, e = tx.Exec(ctx, `UPDATE story_method_invocations SET lifecycle='ended',revision=revision+1 WHERE invocation_id=$1 AND lifecycle='ending'`, p.ID); e != nil {
			return out, e
		}
		if e = productionRunState(ctx, tx, p.RunID, Cancelled, "本次制作已结束，已有成果和原记录保留"); e != nil {
			return out, e
		}
		out.Done = true
		out.Reason = "本次制作已结束，已有成果和原记录保留"
	} else {
		if e = productionRunState(ctx, tx, p.RunID, WaitingInput, out.Reason); e != nil {
			return out, e
		}
	}
	return out, tx.Commit(ctx)
}
