package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
)

type researchProductionAdapter struct{ a *Activities }

func (s researchProductionAdapter) reconcile(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionTickInput) (ProductionTick, error) {
	return s.a.reconcileResearchMethodTx(ctx, tx, p, in)
}
func (s researchProductionAdapter) finish(ctx context.Context, d ProductionDispatch) (ProductionTick, error) {
	return s.a.finishResearchMethodRun(ctx, d, false)
}
func (s researchProductionAdapter) childFailed(ctx context.Context, d ProductionDispatch) error {
	_, e := s.a.finishResearchMethodRun(ctx, d, true)
	return e
}
func (a *Activities) reconcileResearchMethodTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionTickInput) (ProductionTick, error) {
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	if p.DomainProfile == nil || p.DomainProfile.Kind != domain.ResearchMethodProfileV1 || p.DomainProfile.InvocationID != p.ID {
		return out, invocationError("RESEARCH_MODEL_UNVERIFIABLE", "资料写作父计划标记不同")
	}
	r, e := researchSettlementRecordTx(ctx, tx, p)
	if e != nil {
		return out, runtimeDomainError(e)
	}
	active := map[string]bool{}
	for _, id := range in.ActiveRuns {
		active[id] = true
	}
	capacity := p.Spec.MaxConcurrent - len(active)
	rows, e := tx.Query(ctx, `SELECT item_id,generation,operation_id,run_id FROM research_method_generations WHERE invocation_id=$1 AND state IN('queued','running','unknown') ORDER BY created_at,run_id`, p.ID)
	if e != nil {
		return out, e
	}
	pending := []ProductionDispatch{}
	for rows.Next() {
		d := ProductionDispatch{ExecutionKind: "creative-run", Domain: &ProductionDomainDispatchV1{SchemaVersion: 1, Kind: domain.ResearchMethodProfileV1, InvocationID: p.ID}}
		if e = rows.Scan(&d.TaskID, &d.Generation, &d.Domain.OperationID, &d.RunID); e != nil {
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
		run, err := applyRuntimeInputsTx(ctx, tx, d.RunID)
		if err != nil {
			return out, err
		}
		if (p.Control != "" || r.Lifecycle != "active") && !run.State.Terminal() {
			var attempts int
			if e = tx.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, run.ID).Scan(&attempts); e != nil {
				return out, e
			}
			if attempts == 0 && (run.State == Queued || run.State == Paused) {
				next := Paused
				if p.Control == "cancel" || r.Lifecycle != "active" {
					next = Cancelled
				}
				if e = productionRunState(ctx, tx, run.ID, next, "原写作停止意图；此提案尚未派发"); e != nil {
					return out, e
				}
				run.State = next
			}
		}
		if r.Lifecycle == "ending" && !run.State.Terminal() {
			unknown, err := invocationUnresolved(ctx, tx, run.ID)
			if err != nil {
				return out, err
			}
			if unknown {
				if _, e = a.settleResearchMethodRunTx(ctx, tx, p, d, false); e != nil {
					return out, e
				}
				continue
			}
			if !unknown {
				if e = productionRunState(ctx, tx, run.ID, Cancelled, "原已返回结果保留，本次制作停止"); e != nil {
					return out, e
				}
				run.State = Cancelled
			}
		}
		if run.State.Terminal() || run.State == WaitingExternal || run.State == Interrupted {
			if _, e = a.settleResearchMethodRunTx(ctx, tx, p, d, false); e != nil {
				return out, e
			}
			continue
		}
		if p.Control != "" || r.Lifecycle != "active" || capacity <= 0 || run.Control != "" || run.State == Paused || run.State == WaitingInput {
			continue
		}
		cause := lockProductionDomainAttempt(a.Repo.researchSourceContext(ctx), tx, run)
		if cause == nil {
			cause = a.checkResearchMethodModelConfiguration(run)
		}
		if cause != nil {
			if _, e = tx.Exec(ctx, `UPDATE research_method_generations SET reason=$2 WHERE operation_id=$1`, d.Domain.OperationID, cause.Error()); e != nil {
				return out, e
			}
			continue
		}
		if _, e = tx.Exec(ctx, `UPDATE research_method_generations SET state='running',reason='' WHERE operation_id=$1`, d.Domain.OperationID); e != nil {
			return out, e
		}
		out.Dispatch = append(out.Dispatch, d)
		capacity--
	}
	var open, packages int
	if e = tx.QueryRow(ctx, `SELECT count(*) FROM research_method_generations WHERE invocation_id=$1 AND state IN('queued','running','unknown')`, p.ID).Scan(&open); e != nil {
		return out, e
	}
	if e = tx.QueryRow(ctx, `SELECT count(*) FROM research_method_packages WHERE invocation_id=$1`, p.ID).Scan(&packages); e != nil {
		return out, e
	}
	state, reason := WaitingInput, "等待明确资料、论断、大纲、原文或交付操作；模型提案没有自动通过人工核对"
	if len(out.Dispatch) > 0 || len(active) > 0 {
		state, reason = Running, "本次提案由原 Run/Attempt 执行"
	} else if open > 0 {
		reason = "原模型请求尚需核对；未知结果不会自动重发"
	}
	if p.Control == "pause" {
		state, reason = Paused, "原制作已暂停，已发出的结果仍保留"
	}
	if p.Control == "cancel" || r.Lifecycle == "ending" || r.Lifecycle == "ended" {
		state, reason = CancelRequested, "已停止新提案；原未决请求尚需核对"
		if open == 0 && len(active) == 0 {
			if e = researchEndAuthorityTx(ctx, tx, p); e != nil {
				return out, e
			}
			if _, e = tx.Exec(ctx, `UPDATE research_method_invocations SET lifecycle='ended' WHERE invocation_id=$1 AND lifecycle='ending'`, p.ID); e != nil {
				return out, e
			}
			state, reason = Cancelled, "原制作已结束，原文和证据记录保留"
			out.Done = true
		}
	}
	if r.Lifecycle == "complete" && r.Stage == "complete" && packages > 0 && open == 0 && len(active) == 0 {
		state, reason = Succeeded, "已审原稿与真实固定证据包已保存"
		out.Done = true
	}
	if e = productionRunState(ctx, tx, p.RunID, state, reason); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE research_method_invocations SET state=$2,reason=$3,updated_at=now() WHERE invocation_id=$1 AND(state<>$2 OR reason<>$3)`, p.ID, string(state), reason); e != nil {
		return out, e
	}
	out.Reason = reason
	return out, tx.Commit(ctx)
}
func (a *Activities) finishResearchMethodRun(ctx context.Context, d ProductionDispatch, childFailed bool) (ProductionTick, error) {
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	if e := validateProductionDomainDispatch(d); e != nil {
		return out, e
	}
	if d.Domain.Kind != domain.ResearchMethodProfileV1 {
		return out, invocationError("RESEARCH_MODEL_UNVERIFIABLE", "提案派发类型不同")
	}
	tx, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	p, e := lockProduction(ctx, tx, d.Domain.InvocationID)
	if e != nil {
		return out, e
	}
	out, e = a.settleResearchMethodRunTx(ctx, tx, p, d, childFailed)
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (a *Activities) settleResearchMethodRunTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, d ProductionDispatch, childFailed bool) (ProductionTick, error) {
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	identity := d.Domain
	if p.DomainProfile == nil || p.DomainProfile.Kind != domain.ResearchMethodProfileV1 || p.ID != identity.InvocationID {
		return out, invocationError("RESEARCH_MODEL_UNVERIFIABLE", "原父计划不同")
	}
	if e := projectAuthoringAuthority(ctx, tx, p.Scope); e != nil {
		if proofErr := researchEndAuthorityTx(ctx, tx, p); proofErr != nil {
			return out, e
		}
	}
	var state string
	var frozen []byte
	var registered bool
	if e := tx.QueryRow(ctx, `SELECT state,frozen,local_registered FROM research_method_generations WHERE invocation_id=$1 AND item_id=$2 AND generation=$3 AND operation_id=$4 AND run_id=$5`, p.ID, d.TaskID, d.Generation, identity.OperationID, d.RunID).Scan(&state, &frozen, &registered); e != nil {
		return out, e
	}
	if state == "succeeded" || state == "failed" || state == "cancelled" {
		return out, nil
	}
	run, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR SHARE`, d.RunID))
	if e != nil {
		return out, e
	}
	if e = validateResearchMethodModelRun(run); e != nil {
		return out, e
	}
	var saved ResearchMethodModelSelectionV1
	if e = json.Unmarshal(frozen, &saved); e != nil {
		return out, e
	}
	actual := run.ProductionDomain
	if !reflect.DeepEqual(saved, *run.ResearchMethodModel) || invocationIdentity(run.Scope) != invocationIdentity(p.Scope) || actual.InvocationID != p.ID || actual.ItemID != d.TaskID || actual.Generation != d.Generation || actual.OperationID != identity.OperationID {
		return out, invocationError("RESEARCH_MODEL_UNVERIFIABLE", "原候选运行与固定输入不同")
	}
	unresolved, e := invocationUnresolved(ctx, tx, run.ID)
	if e != nil {
		return out, e
	}
	next, reason := "unknown", "原模型结果未知，不能另发请求"
	if !unresolved && run.State != WaitingExternal && run.State != Interrupted {
		switch run.State {
		case Succeeded:
			if e = researchMethodModelCompletionTx(ctx, tx, run); e != nil {
				return out, e
			}
			next, reason = "succeeded", "模型候选已保存，等待作者核对；未修改作品"
		case Failed:
			next, reason = "failed", run.Reason
		case Cancelled:
			next, reason = "cancelled", run.Reason
		default:
			if !childFailed {
				return out, invocationError("RESEARCH_MODEL_PENDING", "原运行尚未结束")
			}
		}
	}
	if next != "unknown" && !registered {
		r, e := researchSettlementRecordTx(ctx, tx, p)
		if e != nil {
			return out, runtimeDomainError(e)
		}
		used, e := domain.ReserveResearchMethodBudgetV1(r.InitialPlan.Input.Budget, r.UsedBudget, 0, 0, 1, 0)
		if e != nil {
			return out, runtimeDomainError(e)
		}
		if _, e = tx.Exec(ctx, `INSERT INTO research_method_budget_allocations(operation_id,invocation_id,allocation)VALUES($1,$2,$3)`, domain.ResearchMethodDerivedID(identity.OperationID, "operation", "result-register"), p.ID, marshal(domain.ResearchMethodBudgetUsageV1{LocalOperations: 1})); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `UPDATE research_method_invocations SET used_budget=$2,records_revision=records_revision+1,updated_at=now() WHERE invocation_id=$1`, p.ID, marshal(used)); e != nil {
			return out, e
		}
		registered = true
	}
	if _, e = tx.Exec(ctx, `UPDATE research_method_generations SET state=$2,reason=$3,local_registered=$4,finished_at=CASE WHEN $2='unknown' THEN NULL ELSE now() END WHERE operation_id=$1`, identity.OperationID, next, reason, registered); e != nil {
		return out, e
	}
	out.Reason = reason
	return out, nil
}
