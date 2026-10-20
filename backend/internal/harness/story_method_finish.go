package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
)

// Completion is a projection of the original Run. It never invokes a provider,
// selects a Take, accepts a stage, or substitutes a missing output with success.
func (a *Activities) finishStoryMethodRun(ctx context.Context, in ProductionDispatch, childFailed bool) (ProductionTick, error) {
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	if e := validateProductionDomainDispatch(in); e != nil {
		return out, e
	}
	d := in.Domain
	if d.Kind != "story-short-v1" {
		return out, invocationError("STORY_METHOD_UNVERIFIABLE", "领域派发类型不一致")
	}
	tx, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	p, e := lockProduction(ctx, tx, d.InvocationID)
	if e != nil {
		return out, e
	}
	out, e = a.settleStoryMethodRunTx(ctx, tx, p, in, childFailed)
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}

func (a *Activities) settleStoryMethodRunTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionDispatch, childFailed bool) (ProductionTick, error) {
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	d := in.Domain
	if p.DomainProfile == nil || p.DomainProfile.Kind != d.Kind || p.DomainProfile.InvocationID != d.InvocationID {
		return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原父计划不匹配")
	}
	var itemRun *string
	var generation int
	var itemState, operationState, sourceDigest string
	var existing []byte
	e := tx.QueryRow(ctx, `SELECT i.run_id,i.generation,i.state,o.state,o.source_digest,o.result FROM story_method_operations o JOIN story_method_items i ON i.id=o.item_id WHERE o.id=$1 AND o.invocation_id=$2 AND o.item_id=$3 AND o.generation=$4 AND o.run_id=$5`, d.OperationID, d.InvocationID, d.ItemID, in.Generation, in.RunID).Scan(&itemRun, &generation, &itemState, &operationState, &sourceDigest, &existing)
	if e != nil {
		return out, e
	}
	// A late callback never reopens an accepted or replaced generation, nor
	// overwrites a prior successful/known-failed completion with an interruption.
	if itemState == "accepted" || generation != in.Generation || itemRun == nil || *itemRun != in.RunID || operationState == "waiting_review" || operationState == "succeeded" || operationState == "failed" || operationState == "cancelled" {
		return out, nil
	}
	run, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR SHARE`, in.RunID))
	if e != nil {
		return out, e
	}
	r := run.ProductionDomain
	if r == nil || r.SchemaVersion != 1 || r.Kind != d.Kind || r.InvocationID != d.InvocationID || r.OperationID != d.OperationID || r.ItemID != d.ItemID || r.Generation != in.Generation || r.SourceDigest != sourceDigest || invocationIdentity(run.Scope) != invocationIdentity(p.Scope) {
		return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原阶段运行证明不匹配")
	}
	unresolved, e := invocationUnresolved(ctx, tx, run.ID)
	if e != nil {
		return out, e
	}
	next, reason := "unknown", run.Reason
	if unresolved || run.State == WaitingExternal || run.State == Interrupted {
		reason = "原外部请求或运行仍需核对；不能重做"
	} else {
		switch run.State {
		case Succeeded:
			next = "waiting_review"
			reason = "原运行已返回，候选完整性与作者接收仍待核对"
		case Failed:
			next = "failed"
		case Cancelled:
			next = "cancelled"
		default:
			if !childFailed {
				return out, invocationError("STORY_METHOD_RUN_PENDING", "原运行尚未结束")
			}
			reason = "子工作流中断，保留原Run核对；未标记业务失败"
		}
	}
	proof := struct {
		RunID      string `json:"runId"`
		Revision   int64  `json:"revision"`
		State      State  `json:"state"`
		Reason     string `json:"reason"`
		Result     any    `json:"result"`
		Unresolved bool   `json:"unresolved"`
	}{run.ID, run.Revision, run.State, run.Reason, run.Result, unresolved}
	raw, e := json.Marshal(proof)
	if e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_operations SET state=$2,result=$3 WHERE id=$1`, d.OperationID, next, raw); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE story_method_items SET state=$2,reason=$3,revision=revision+1 WHERE id=$1`, d.ItemID, next, reason); e != nil {
		return out, e
	}
	if e = settleStoryMethodBudgetTx(ctx, tx, d.OperationID, run, next == "unknown"); e != nil {
		return out, e
	}
	out.Reason = reason
	return out, nil
}
