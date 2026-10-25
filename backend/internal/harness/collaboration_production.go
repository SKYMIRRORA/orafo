package harness

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type collaborationProductionAdapter struct{ a *Activities }

func (s collaborationProductionAdapter) reconcile(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionTickInput) (ProductionTick, error) {
	return s.a.reconcileCollaborationTx(ctx, tx, p, in)
}
func (s collaborationProductionAdapter) finish(ctx context.Context, in ProductionDispatch) (ProductionTick, error) {
	return s.a.finishCollaboration(ctx, in, false)
}
func (s collaborationProductionAdapter) childFailed(ctx context.Context, in ProductionDispatch) error {
	_, e := s.a.finishCollaboration(ctx, in, true)
	return e
}
func collaborationTasksTx(ctx context.Context, tx pgx.Tx, id string) ([]ProductionTask, error) {
	rows, e := tx.Query(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE plan_id=$1 ORDER BY created_at,id`, id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []ProductionTask{}
	for rows.Next() {
		t, err := scanProductionTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
func (a *Activities) freezeCollaborationDependenciesTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, t ProductionTask, tasks []ProductionTask) error {
	c, e := collaborationContextTx(ctx, tx, t.RunID)
	if e != nil {
		return e
	}
	deps := []CollaborationDependency{}
	for _, local := range t.Spec.DependsOn {
		var parent ProductionTask
		for _, candidate := range tasks {
			if candidate.Spec.LocalID == local {
				parent = candidate
			}
		}
		if parent.ID == "" || parent.State != "delivered" {
			return collaborationError("COLLABORATION_DEPENDENCY_REQUIRED", "真实依赖候选尚未交付")
		}
		var artifactID string
		var raw []byte
		e = tx.QueryRow(ctx, `SELECT a.id,c.result FROM production_artifacts a JOIN collaboration_contexts c ON c.run_id=a.run_id WHERE a.task_id=$1 AND a.generation=$2 AND a.contract_passed AND a.disposition='delivered'`, parent.ID, parent.Generation).Scan(&artifactID, &raw)
		if e != nil {
			return e
		}
		receipts, err := collaborationReceiptsTx(ctx, tx, parent.RunID)
		if err != nil {
			return err
		}
		deps = append(deps, CollaborationDependency{TaskID: parent.ID, LocalID: local, Generation: parent.Generation, RunID: parent.RunID, ArtifactID: artifactID, SHA256: collaborationHash(json.RawMessage(raw)), Result: raw, ToolReceipts: receipts})
	}
	c.Dependencies = deps
	c.InputDigest = collaborationContextDigest(c)
	if _, e = tx.Exec(ctx, `UPDATE collaboration_contexts SET input_digest=$2,context=$3 WHERE run_id=$1 AND result IS NULL`, t.RunID, c.InputDigest, marshal(c)); e != nil {
		return e
	}
	run, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, t.RunID))
	if e != nil {
		return e
	}
	if run.State != Queued {
		return collaborationError("COLLABORATION_DEPENDENCY_CONFLICT", "原岗位已开始，不能换入其他上下文")
	}
	run.ProductionDomain.SourceDigest = c.InputDigest
	_, e = tx.Exec(ctx, `UPDATE runtime_runs SET data=$2 WHERE id=$1`, run.ID, marshal(run))
	return e
}
func (a *Activities) reconcileCollaborationTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionTickInput) (ProductionTick, error) {
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	if p.DomainProfile == nil || p.DomainProfile.Kind != CollaborationProfile || p.DomainProfile.InvocationID != p.ID {
		return out, collaborationError("COLLABORATION_BINDING_INVALID", "协作父计划绑定无效")
	}
	var bound bool
	if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM collaboration_plans WHERE plan_id=$1)`, p.ID).Scan(&bound); e != nil {
		return out, e
	}
	if !bound {
		return out, collaborationError("COLLABORATION_BINDING_INVALID", "缺少原准入与费用批准")
	}
	if p.State.Terminal() {
		out.Done = true
		return out, tx.Commit(ctx)
	}
	tasks, e := collaborationTasksTx(ctx, tx, p.ID)
	if e != nil {
		return out, e
	}
	active := map[string]bool{}
	for _, id := range in.ActiveRuns {
		active[id] = true
	}
	running := 0
	delivered := 0
	cancelled := 0
	for i := range tasks {
		t := &tasks[i]
		if t.State == "running" {
			running++
			run, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, t.RunID))
			if err != nil {
				return out, err
			}
			if run.State.Terminal() && p.Control == "" && t.Control == "" {
				if e = a.settleCollaborationTaskTx(ctx, tx, p, *t, run, false); e != nil {
					return out, e
				}
				updated, err := scanProductionTask(tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE id=$1`, t.ID))
				if err != nil {
					return out, err
				}
				*t = updated
				running--
			}
			if run.State.Terminal() && p.Control == "cancel" {
				if unresolved, err := invocationUnresolved(ctx, tx, run.ID); err != nil {
					return out, err
				} else if !unresolved {
					if _, e = tx.Exec(ctx, `UPDATE production_tasks SET state='cancelled',reason='父计划取消；原结果保留',revision=revision+1 WHERE id=$1`, t.ID); e != nil {
						return out, e
					}
					t.State = "cancelled"
					running--
				}
			}
		}
		if t.State == "delivered" {
			delivered++
		}
		if t.State == "cancelled" {
			cancelled++
		}
	}
	if p.Control == "cancel" {
		// Stop admission immediately; ongoing unknown child operations stay attached
		// to their original Run and cannot be relabeled remotely cancelled.
		for _, t := range tasks {
			if t.State == "queued" {
				if _, e = tx.Exec(ctx, `UPDATE production_tasks SET state='cancelled',reason='parent cancelled before dispatch',revision=revision+1 WHERE id=$1`, t.ID); e != nil {
					return out, e
				}
				if e = productionRunState(ctx, tx, t.RunID, Cancelled, "parent cancelled before dispatch"); e != nil {
					return out, e
				}
			}
		}
		state := CancelRequested
		var pendingChildren bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM collaboration_tool_admission_outbox WHERE plan_id=$1 AND NOT stop_proven)`, p.ID).Scan(&pendingChildren); e != nil {
			return out, e
		}
		if running == 0 && len(active) == 0 && !pendingChildren {
			state = Cancelled
			out.Done = true
		}
		if e = productionRunState(ctx, tx, p.RunID, state, "停止新的模型与工具准入；原执行和未知费用继续保留"); e != nil {
			return out, e
		}
		return out, tx.Commit(ctx)
	}
	if p.Control == "pause" {
		if e = productionRunState(ctx, tx, p.RunID, Paused, "计划已暂停，原Run与依赖保留"); e != nil {
			return out, e
		}
		return out, tx.Commit(ctx)
	}
	capacity := p.Spec.MaxConcurrent - running
	for i := range tasks {
		t := &tasks[i]
		if capacity <= 0 {
			break
		}
		if t.State != "queued" || t.Control != "" {
			continue
		}
		ready := true
		for _, local := range t.Spec.DependsOn {
			found := false
			for _, dep := range tasks {
				if dep.Spec.LocalID == local && dep.State == "delivered" {
					found = true
				}
			}
			ready = ready && found
		}
		if !ready {
			continue
		}
		c, err := collaborationContextTx(ctx, tx, t.RunID)
		if err != nil {
			return out, err
		}
		if err = a.Repo.checkCollaborationSourceTx(ctx, tx, c.Prepared); err != nil {
			if _, e = tx.Exec(ctx, `UPDATE production_tasks SET state='blocked',reason=$2,revision=revision+1 WHERE id=$1`, t.ID, err.Error()); e != nil {
				return out, e
			}
			continue
		}
		if e = a.freezeCollaborationDependenciesTx(ctx, tx, p, *t, tasks); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `UPDATE production_tasks SET state='running',reason='',revision=revision+1,updated_at=now() WHERE id=$1 AND state='queued'`, t.ID); e != nil {
			return out, e
		}
		out.Dispatch = append(out.Dispatch, ProductionDispatch{ExecutionKind: "creative-run", TaskID: t.ID, RunID: t.RunID, Generation: t.Generation, Domain: &ProductionDomainDispatchV1{SchemaVersion: 1, Kind: CollaborationProfile, InvocationID: p.ID, OperationID: t.RunID, ItemID: t.ID}})
		t.State = "running"
		capacity--
		running++
	}
	state := WaitingInput
	reason := "待依赖、固定输入核对或原执行恢复；不会自动采用"
	if delivered == len(tasks) {
		reason = "三岗真实工具链候选已交付，等待作者审阅；可按依赖局部返工或显式结案"
	} else if running > 0 || len(active) > 0 {
		state = Running
		reason = "独立岗位按依赖与总并发上限执行"
	} else if cancelled == len(tasks) {
		state = Cancelled
		out.Done = true
	}
	if e = productionRunState(ctx, tx, p.RunID, state, reason); e != nil {
		return out, e
	}
	out.Reason = reason
	return out, tx.Commit(ctx)
}
func (a *Activities) settleCollaborationTaskTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, t ProductionTask, run Run, childFailed bool) error {
	var exists bool
	if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_artifacts WHERE task_id=$1 AND generation=$2 AND run_id=$3)`, t.ID, t.Generation, run.ID).Scan(&exists); e != nil {
		return e
	}
	if exists {
		return nil
	}
	if t.RunID != run.ID || t.Generation != run.ProductionGeneration {
		return nil
	}
	if p.Control != "" || t.Control != "" {
		return nil
	}
	if unresolved, e := invocationUnresolved(ctx, tx, run.ID); e != nil {
		return e
	} else if unresolved {
		return collaborationError("COLLABORATION_OUTCOME_UNRESOLVED", "原供应商请求未知，保留原Run不重派")
	}
	if childFailed || run.State != Succeeded {
		state := "failed"
		if !run.State.Terminal() {
			state = "interrupted"
		}
		_, e := tx.Exec(ctx, `UPDATE production_tasks SET state=$2,reason=$3,revision=revision+1,updated_at=now() WHERE id=$1 AND run_id=$4`, t.ID, state, "原岗位执行未成功；仅核对原Run，不创建替代派发", run.ID)
		return e
	}
	if e := a.Repo.checkCollaborationRunTx(ctx, tx, run); e != nil {
		_, err := tx.Exec(ctx, `UPDATE production_tasks SET state='blocked',reason=$2,revision=revision+1 WHERE id=$1`, t.ID, e.Error())
		return err
	}
	var raw []byte
	if e := tx.QueryRow(ctx, `SELECT result FROM collaboration_contexts WHERE run_id=$1 AND result IS NOT NULL`, run.ID).Scan(&raw); e != nil {
		return e
	}
	c, e := collaborationContextTx(ctx, tx, run.ID)
	if e != nil {
		return e
	}
	receipts, e := collaborationReceiptsTx(ctx, tx, run.ID)
	if e != nil {
		return e
	}
	var result CollaborationResult
	if json.Unmarshal(raw, &result) != nil {
		return collaborationError("COLLABORATION_RESULT_INVALID", "原岗位结果无法读取")
	}
	if e = validateCollaborationResult(c, result, receipts); e != nil {
		return e
	}
	artifact := ProductionArtifact{ID: uuid.NewSHA1(uuid.NameSpaceOID, []byte("collaboration-candidate:"+run.ID)).String(), Kind: "collaboration." + c.RoleID, Refs: []string{}, Report: map[string]any{"schemaVersion": 1, "roleId": c.RoleID, "result": result, "resultSHA256": collaborationHash(json.RawMessage(raw)), "inputDigest": c.InputDigest, "contextManifest": c.Dependencies, "toolReceipts": receipts, "adopted": false}, Checks: []string{"original-model-run", "actual-required-tool-receipts", "current-source-and-dependency-generations", "candidate-only"}, ContractPassed: true, SourceRevision: t.Frozen.ObjectRevision, Disposition: "delivered"}
	modelCalls, err := collaborationModelCalls(ctx, tx, p.ID, run.ID)
	if err != nil {
		return err
	}
	artifact.Report["modelCalls"] = modelCalls
	if e = insertProductionArtifact(ctx, tx, t, artifact); e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `UPDATE production_tasks SET state='delivered',reason='候选待作者审阅，未自动采用',revision=revision+1,updated_at=now() WHERE id=$1 AND run_id=$2 AND generation=$3`, t.ID, t.RunID, t.Generation)
	return e
}
func (a *Activities) finishCollaboration(ctx context.Context, in ProductionDispatch, childFailed bool) (ProductionTick, error) {
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	tx, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	p, e := lockProduction(ctx, tx, in.Domain.InvocationID)
	if e != nil {
		return out, e
	}
	t, e := scanProductionTask(tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE id=$1 AND plan_id=$2`, in.TaskID, p.ID))
	if e != nil {
		return out, e
	}
	run, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, in.RunID))
	if e != nil {
		return out, e
	}
	if !isCollaborationRun(run) || run.ProductionDomain.ItemID != in.TaskID || run.ProductionDomain.Generation != in.Generation {
		return out, fmt.Errorf("COLLABORATION_DISPATCH_INVALID")
	}
	if e = a.settleCollaborationTaskTx(ctx, tx, p, t, run, childFailed); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
