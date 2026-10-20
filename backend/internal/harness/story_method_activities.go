package harness

import (
	"context"
	"github.com/jackc/pgx/v5"
)

// Called by the original Production workflow under the original parent lock.
// Domain groups do not become successful merely because legacy Tasks is empty.
func (a *Activities) reconcileStoryMethodTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionTickInput) (ProductionTick, error) {
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	var lifecycle string
	if e := tx.QueryRow(ctx, `SELECT lifecycle FROM story_method_invocations WHERE invocation_id=$1`, p.ID).Scan(&lifecycle); e != nil {
		return out, e
	}
	if lifecycle != "open" {
		return a.reconcileStoryMethodEndingTx(ctx, tx, p, in, lifecycle)
	}
	if e := projectAuthoringAuthority(ctx, tx, p.Scope); e != nil {
		return out, e
	}
	if e := validateBranch(ctx, tx, p.Scope, true); e != nil {
		return out, e
	}
	if e := checkProjectProduction(ctx, tx, p.Scope); e != nil {
		return out, e
	}
	active := map[string]bool{}
	for _, id := range in.ActiveRuns {
		active[id] = true
	}
	capacity := p.Spec.MaxConcurrent - len(active)
	rows, e := tx.Query(ctx, `SELECT o.id::text,o.item_id::text,o.generation,o.run_id FROM story_method_operations o JOIN story_method_items i ON i.id=o.item_id WHERE o.invocation_id=$1 AND o.kind IN ('creative-media','creative-sound','creative-idea') AND o.state IN ('prepared','running') AND i.generation=o.generation AND i.run_id=o.run_id AND i.state IN ('queued','running') ORDER BY o.created_at,o.id`, p.ID)
	if e != nil {
		return out, e
	}
	pending := []ProductionDispatch{}
	for rows.Next() {
		var id, item, run string
		var generation int
		if e = rows.Scan(&id, &item, &generation, &run); e != nil {
			rows.Close()
			return out, e
		}
		pending = append(pending, ProductionDispatch{TaskID: item, RunID: run, Generation: generation, ExecutionKind: "creative-run", Domain: &ProductionDomainDispatchV1{SchemaVersion: 1, Kind: "story-short-v1", InvocationID: p.ID, OperationID: id, ItemID: item}})
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	for _, dispatch := range pending {
		if active[dispatch.RunID] {
			continue
		}
		run, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR SHARE`, dispatch.RunID))
		if e != nil {
			return out, e
		}
		if run.State.Terminal() || run.State == WaitingExternal || run.State == Interrupted {
			if _, e = a.settleStoryMethodRunTx(ctx, tx, p, dispatch, false); e != nil {
				return out, e
			}
			continue
		}
		if capacity <= 0 {
			continue
		}
		// The same original child workflow is dispatched on an activity replay;
		// no new Run or operation is allocated by reconciliation.
		cause := lockProductionDomainAttempt(ctx, tx, run)
		if cause == nil {
			cause = a.checkStoryMethodMediaConfiguration(run)
		}
		if cause == nil {
			cause = a.checkStoryMethodSoundConfiguration(run)
		}
		if cause == nil {
			cause = a.checkStoryMethodIdeaConfiguration(run)
		}
		if cause != nil {
			if _, e = tx.Exec(ctx, `UPDATE story_method_items SET reason=$2 WHERE id=$1`, dispatch.TaskID, cause.Error()); e != nil {
				return out, e
			}
			continue
		}
		if _, e = tx.Exec(ctx, `UPDATE story_method_operations SET state='running' WHERE id=$1`, dispatch.Domain.OperationID); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `UPDATE story_method_items SET state='running',reason='',revision=revision+1 WHERE id=$1 AND state<>'running'`, dispatch.TaskID); e != nil {
			return out, e
		}
		out.Dispatch = append(out.Dispatch, dispatch)
		capacity--
	}
	var groups, accepted, packages, operations int
	if e := tx.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE state='accepted' AND accepted_result_id IS NOT NULL) FROM story_method_groups WHERE invocation_id=$1`, p.ID).Scan(&groups, &accepted); e != nil {
		return out, e
	}
	if groups != 6 {
		return out, invocationError("STORY_METHOD_UNVERIFIABLE", "方法阶段资料不完整，未继续派发")
	}
	if e := tx.QueryRow(ctx, `SELECT count(*) FROM story_method_packages WHERE invocation_id=$1`, p.ID).Scan(&packages); e != nil {
		return out, e
	}
	if e := tx.QueryRow(ctx, `SELECT count(*) FROM story_method_operations WHERE invocation_id=$1 AND state IN('prepared','running','unknown')`, p.ID).Scan(&operations); e != nil {
		return out, e
	}
	state, reason := WaitingInput, "待原稿核对、明确阶段操作或人工验收"
	if accepted == 6 && packages > 0 && operations == 0 && len(in.ActiveRuns) == 0 {
		state, reason = Succeeded, "六组结果与固定交付已经作者确认"
		out.Done = true
	}
	if operations > 0 || len(in.ActiveRuns) > 0 {
		state, reason = Running, "原阶段执行仍需核对"
	}
	if e := productionRunState(ctx, tx, p.RunID, state, reason); e != nil {
		return out, e
	}
	out.Reason = reason
	return out, tx.Commit(ctx)
}
