package harness

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"net/http"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"strings"
	"time"
)

type ProductionTickInput struct {
	PlanID     string   `json:"planId"`
	ActiveRuns []string `json:"activeRuns"`
}

func (a *Activities) ProductionChildFailed(ctx context.Context, in ProductionDispatch) error {
	if in.Domain != nil {
		if e := validateProductionDomainDispatch(in); e != nil {
			return e
		}
		adapter, e := a.productionDomain(in.Domain.Kind)
		if e != nil {
			return e
		}
		return adapter.childFailed(ctx, in)
	}
	t, e := a.Repo.ProductionTask(ctx, in.TaskID)
	if e != nil {
		return e
	}
	tx, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if _, e = lockProduction(ctx, tx, t.PlanID); e != nil {
		return e
	}
	if bound, err := invocationPlan(ctx, tx, t.PlanID); err != nil {
		return err
	} else if bound {
		var settled bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_artifacts WHERE task_id=$1 AND generation=$2 AND run_id=$3) OR EXISTS(SELECT 1 FROM production_tasks WHERE id=$1 AND run_id=$3 AND state='accepted')`, in.TaskID, in.Generation, in.RunID).Scan(&settled); err != nil {
			return err
		}
		if settled {
			return nil
		}
	}
	if _, e = tx.Exec(ctx, `UPDATE production_tasks SET state='interrupted',reason='CHILD_INTERRUPTED: 子工作流中断，已登记结果保留；核对原执行后再继续',revision=revision+1 WHERE id=$1 AND run_id=$2 AND control=''`, in.TaskID, in.RunID); e != nil {
		return e
	}
	if e = productionRunState(ctx, tx, in.RunID, Interrupted, "CHILD_INTERRUPTED: 查看原执行记录，禁止自动重发未知付费请求"); e != nil {
		return e
	}
	return tx.Commit(ctx)
}

func (a *Activities) ProductionReconcile(ctx context.Context, in ProductionTickInput) (ProductionTick, error) {
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	// Stop collection calls original child controls without a coordinator lock.
	// Admission itself is fenced inside each child's local transaction.
	if e := a.reconcileCollaborationChildStops(ctx, in.PlanID); e != nil {
		return out, e
	}
	tx, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	p, e := lockProduction(ctx, tx, in.PlanID)
	if e != nil {
		return out, e
	}
	if p.DomainProfile != nil {
		adapter, e := a.productionDomain(p.DomainProfile.Kind)
		if e != nil {
			return out, e
		}
		return adapter.reconcile(ctx, tx, p, in)
	}
	return a.reconcileProductionTasksTx(ctx, tx, p, in)
}

func (a *Activities) reconcileProductionTasksTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionTickInput) (ProductionTick, error) {
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	var e error
	if bound, err := storyMethodPlanTx(ctx, tx, p.ID); err != nil {
		return out, err
	} else if bound {
		return out, invocationError("STORY_METHOD_UNVERIFIABLE", "领域计划标记缺失，未按空普通任务完成")
	}
	var characterBound bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM character_method_invocations WHERE invocation_id=$1)`, p.ID).Scan(&characterBound); e != nil {
		return out, e
	}
	if characterBound {
		return out, invocationError("CHARACTER_METHOD_UNVERIFIABLE", "领域计划标记缺失，未按空普通任务完成")
	}
	if e = a.Repo.applyProductionInputs(ctx, tx, &p, a.LoadAsset); e != nil {
		return out, e
	}
	rows, e := tx.Query(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE plan_id=$1 ORDER BY created_at,id`, p.ID)
	if e != nil {
		return out, e
	}
	tasks := []ProductionTask{}
	for rows.Next() {
		t, err := scanProductionTask(rows)
		if err != nil {
			rows.Close()
			return out, err
		}
		tasks = append(tasks, t)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	states := map[string]string{}
	active := map[string]bool{}
	for _, id := range in.ActiveRuns {
		active[id] = true
	}
	for _, t := range tasks {
		states[t.Spec.LocalID] = t.State
	}
	allowed := productionAuthority(ctx, tx, p.Scope, p.Scope.ActorID, true)
	if allowed == nil {
		allowed = checkProjectProduction(ctx, tx, p.Scope)
	}
	capacity := p.Spec.MaxConcurrent - len(active)
	accepted, cancelled := 0, 0
	expired := time.Since(p.CreatedAt) > time.Duration(p.Spec.Budget.MaxDurationSeconds)*time.Second
	for _, t := range tasks {
		if t.State == "accepted" {
			accepted++
			continue
		}
		if t.State == "cancelled" {
			if e = settleCancelledProductionPlaceholder(ctx, tx, p, t, active[t.RunID]); e != nil {
				return out, e
			}
			cancelled++
			continue
		}
		if t.State != "queued" && t.State != "running" {
			continue
		}
		if active[t.RunID] && t.Control == "" {
			var runState State
			var runReason string
			if e = tx.QueryRow(ctx, `SELECT state,reason FROM runtime_runs WHERE id=$1`, t.RunID).Scan(&runState, &runReason); e != nil {
				return out, e
			}
			if runState == WaitingInput || runState == WaitingExternal || runState == Paused || runState == Interrupted {
				if _, e = tx.Exec(ctx, `UPDATE production_tasks SET state=$2,reason=$3,revision=revision+1 WHERE id=$1 AND (state<>$2 OR reason<>$3)`, t.ID, string(runState), runReason); e != nil {
					return out, e
				}
			}
		}
		if t.Control != "" || active[t.RunID] {
			continue
		}
		reason := ""
		if allowed != nil {
			reason = allowed.Error()
		}
		if expired {
			reason = "PLAN_DEADLINE_REACHED: 计划时限已到，不再派发新工作"
		}
		if reason != "" {
			if _, e = tx.Exec(ctx, `UPDATE production_tasks SET state='blocked',reason=$2,revision=revision+1 WHERE id=$1`, t.ID, reason); e != nil {
				return out, e
			}
			continue
		}
		deps := true
		for _, id := range t.Spec.DependsOn {
			deps = deps && (states[id] == "accepted" || (p.DomainProfile != nil && p.DomainProfile.Kind == "drama-agents-v1" && states[id] == "delivered"))
		}
		if !deps || capacity <= 0 {
			continue
		}
		if p.DomainProfile != nil && p.DomainProfile.Kind == "drama-agents-v1" {
			if err := a.Repo.checkDramaTaskDispatchTx(ctx, tx, p, t); err != nil {
				if _, e = tx.Exec(ctx, `UPDATE production_tasks SET reason=$2 WHERE id=$1`, t.ID, err.Error()); e != nil {
					return out, e
				}
				continue
			}
		}
		if _, err := creativeTaskPins(ctx, tx, p, t); err != nil {
			var re *RuntimeError
			if !errors.As(err, &re) {
				return out, err
			}
			// Waiting for a declared choice is not a plan/task semantic edit.
			if _, e = tx.Exec(ctx, `UPDATE production_tasks SET reason=$2 WHERE id=$1`, t.ID, err.Error()); e != nil {
				return out, e
			}
			continue
		}
		if e = a.Repo.prepareInvocationDependencies(ctx, tx, p, t); e != nil {
			return out, e
		}
		// Same-object jobs may run only when independent candidates are requested.
		// No child is granted adoption or timeline mutation tools.
		if _, e = tx.Exec(ctx, `UPDATE production_tasks SET state='running',reason='',revision=revision+1,updated_at=now() WHERE id=$1`, t.ID); e != nil {
			return out, e
		}
		dispatch := ProductionDispatch{TaskID: t.ID, RunID: t.RunID, Generation: t.Generation, Provider: strings.HasPrefix(t.Spec.Recipe, "provider.")}
		if p.DomainProfile != nil && p.DomainProfile.Kind == "drama-agents-v1" {
			child, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, t.RunID))
			if err != nil {
				return out, err
			}
			dispatch.Provider = false
			dispatch.ExecutionKind = "creative-run"
			dispatch.Domain = &ProductionDomainDispatchV1{SchemaVersion: 1, Kind: "drama-agents-v1", InvocationID: p.ID, OperationID: child.ProductionDomain.OperationID, ItemID: t.ID}
		}
		out.Dispatch = append(out.Dispatch, dispatch)
		capacity--
	}
	state := WaitingInput
	reason := "待任务输入、人工验收或依赖完成；已交付结果保留"
	if len(out.Dispatch) > 0 || len(active) > 0 {
		state = Running
		reason = "子任务按依赖和并发上限执行"
	}
	if accepted+cancelled == len(tasks) && len(active) == 0 {
		out.Done = true
		if cancelled > 0 {
			state = Cancelled
			reason = "制作计划已结束，合格兄弟结果继续保留"
		} else {
			state = Succeeded
			reason = "全部子目标已通过产物合同与要求的验收"
		}
	}
	if e = productionRunState(ctx, tx, p.RunID, state, reason); e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	return out, nil
}
func insertProductionArtifact(ctx context.Context, tx pgx.Tx, t ProductionTask, a ProductionArtifact) error {
	if a.Refs == nil {
		a.Refs = []string{}
	}
	if a.Checks == nil {
		a.Checks = []string{}
	}
	if a.Report == nil {
		a.Report = map[string]any{}
	}
	_, e := tx.Exec(ctx, `INSERT INTO production_artifacts(id,task_id,generation,run_id,kind,refs,report,checks,contract_passed,source_revision,disposition) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) ON CONFLICT(task_id,generation) DO NOTHING`, a.ID, t.ID, t.Generation, t.RunID, a.Kind, marshal(a.Refs), marshal(a.Report), marshal(a.Checks), a.ContractPassed, a.SourceRevision, a.Disposition)
	return e
}
func (a *Activities) ProductionFinish(ctx context.Context, in ProductionDispatch) (ProductionTick, error) {
	if in.Domain != nil {
		if e := validateProductionDomainDispatch(in); e != nil {
			return ProductionTick{}, e
		}
		adapter, e := a.productionDomain(in.Domain.Kind)
		if e != nil {
			return ProductionTick{}, e
		}
		return adapter.finish(ctx, in)
	}
	run, e := a.Repo.Get(ctx, in.RunID)
	if e != nil {
		return ProductionTick{}, e
	}
	task, e := a.Repo.ProductionTask(ctx, in.TaskID)
	if e != nil {
		return ProductionTick{}, e
	}
	// Read the immutable generation, including when correction/return superseded it.
	var raw, frozen []byte
	if e = a.Repo.Pool.QueryRow(ctx, `SELECT spec,frozen FROM production_task_runs WHERE task_id=$1 AND generation=$2 AND run_id=$3`, in.TaskID, in.Generation, in.RunID).Scan(&raw, &frozen); e != nil {
		return ProductionTick{}, e
	}
	old := task
	old.Generation = in.Generation
	old.RunID = in.RunID
	json.Unmarshal(raw, &old.Spec)
	json.Unmarshal(frozen, &old.Frozen)
	// A coordinator replay is not evidence that an external operation ended.
	// Unknown requests stay attached to their original Run/Attempt recovery.
	if unresolved, err := invocationUnresolved(ctx, a.Repo.Pool, in.RunID); err != nil {
		return ProductionTick{}, err
	} else if unresolved || run.State == WaitingExternal || run.State == Interrupted {
		return ProductionTick{}, &RuntimeError{"PRODUCTION_OUTCOME_UNRESOLVED", "原供应商请求结果尚未核明，请查询原执行；不能登记终态或重复提交"}
	}
	refs := run.Result.ArtifactRefs
	artifact := ProductionArtifact{ID: uuid.NewString(), Kind: old.Spec.Recipe, Refs: refs, SourceRevision: old.Frozen.ObjectRevision, Disposition: "delivered"}
	checks, checkErr := checkProductionRefs(ctx, a.Repo.Pool, run.Scope, old.Spec, refs)
	if checkErr == nil {
		additional, err := a.checkInvocationOutput(ctx, run, old, refs)
		checks = append(checks, additional...)
		checkErr = err
	}
	artifact.Checks = checks
	artifact.ContractPassed = checkErr == nil
	if old.Spec.Recipe == "asset.inspect" {
		return ProductionTick{}, errors.New("INSPECTION_MUST_SETTLE_REPORT")
	}
	reason := run.Reason
	if run.State == Failed || run.State == Cancelled {
		artifact.ContractPassed = false
	}
	if checkErr != nil {
		if run.State == Failed && strings.TrimSpace(reason) != "" {
			// Missing output is a consequence of a known provider failure. Keep
			// the primary cause visible and retain validation as a secondary fact.
			artifact.Report = map[string]any{"primaryFailure": reason, "secondaryFailure": checkErr.Error()}
		} else {
			reason = checkErr.Error()
		}
	}
	if e = a.guard(ctx, run); e != nil {
		artifact.ContractPassed = false
		reason = "AUTH_REVOKED: 输出未通过当前访问核验"
	}
	return a.settleProduction(ctx, old, artifact, reason)
}
func (a *Activities) settleProduction(ctx context.Context, t ProductionTask, artifact ProductionArtifact, reason string) (ProductionTick, error) {
	out := ProductionTick{Done: true}
	tx, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if t.Spec.Recipe == productVisualRenderRecipe {
		if e = lockProductVisualRenderMethod(ctx, tx, t.PlanID); e != nil {
			return out, e
		}
	}
	p, e := lockProduction(ctx, tx, t.PlanID)
	if e != nil {
		return out, e
	}
	dramaAuthorityBlocked := false
	if p.DomainProfile != nil && p.DomainProfile.Kind == "drama-agents-v1" {
		// A completed provider receipt survives loss of authority. Publishing its
		// findings or closing an original issue is a new domain write, however.
		// Keep the parent -> project -> member -> task lock order, and hold the
		// authoring locks until artifact/decision commit so a concurrent archive
		// or role change cannot slip between a preflight check and settlement.
		if err := projectAuthoringAuthority(ctx, tx, p.Scope); err != nil {
			var denied *RuntimeError
			if !errors.As(err, &denied) {
				return out, err
			}
			dramaAuthorityBlocked = true
			artifact.Disposition = "retained_previous_direction"
			reason = denied.Code + ": 原岗位结果已保留，当前工程权限不允许继续记录问题或复验"
		}
	}
	current, e := scanProductionTask(tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE id=$1 FOR UPDATE`, t.ID))
	if e != nil {
		return out, e
	}
	if t.Spec.Recipe == productVisualRenderRecipe {
		var recorded string
		err := tx.QueryRow(ctx, `SELECT run_id FROM production_artifacts WHERE task_id=$1 AND generation=$2`, t.ID, t.Generation).Scan(&recorded)
		if err == nil {
			if recorded != t.RunID {
				return out, productVisualLocalError("原产物回执不属于这个Run")
			}
			return out, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return out, err
		}
		if _, err = a.ProductVisualLocal.gateTx(ctx, tx, p, current); err != nil {
			if productVisualPaused(err) {
				// An explicitly paused local render is resumable using the same
				// binding and spooled PNG. Do not turn pause into a failed receipt.
				return ProductionTick{}, nil
			}
			if !productVisualSemanticError(err) {
				return out, err
			}
			artifact.Disposition = "retained_previous_direction"
			artifact.ContractPassed = false
			artifact.Report["bindingBlocked"] = err.Error()
			reason = err.Error()
		}
	}
	if bound, err := invocationPlan(ctx, tx, p.ID); err != nil {
		return out, err
	} else if bound {
		// Temporal may replay Finish after its committed response was lost. An
		// already-recorded generation is immutable, including later human review.
		var recordedRun string
		err = tx.QueryRow(ctx, `SELECT run_id FROM production_artifacts WHERE task_id=$1 AND generation=$2`, t.ID, t.Generation).Scan(&recordedRun)
		if err == nil {
			if recordedRun != t.RunID {
				return out, invocationError("METHOD_ARTIFACT_CONFLICT", "原阶段产物身份不匹配")
			}
			return out, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return out, err
		}
		if current.State == "accepted" && current.Generation == t.Generation {
			return out, invocationError("METHOD_ARTIFACT_CONFLICT", "原确认产物尚不可核验，保持原确认记录")
		}
	}
	if p.DomainProfile != nil && p.DomainProfile.Kind == "drama-agents-v1" {
		var recorded string
		err := tx.QueryRow(ctx, `SELECT run_id FROM production_artifacts WHERE task_id=$1 AND generation=$2`, t.ID, t.Generation).Scan(&recorded)
		if err == nil {
			if recorded != t.RunID {
				return out, invocationError("DRAMA_ARTIFACT_CONFLICT", "原产物身份不同")
			}
			return out, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return out, err
		}
		var raw []byte
		if e = tx.QueryRow(ctx, `SELECT binding FROM drama_agent_task_bindings WHERE task_id=$1 AND generation=$2`, t.ID, t.Generation).Scan(&raw); e != nil {
			return out, e
		}
		var binding DramaTaskBinding
		if e = json.Unmarshal(raw, &binding); e != nil {
			return out, e
		}
		original, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, t.RunID))
		if e != nil {
			return out, e
		}
		if err = a.Repo.checkDramaSourcesTx(ctx, tx, original, binding); err != nil {
			artifact.Disposition = "retained_previous_direction"
			reason = err.Error()
		}
	}
	var fresh ProductionFrozen
	if specialized, handled, err := professionalTaskFrozenTx(ctx, tx, p, t); handled {
		fresh, e = specialized, err
	} else if p.DomainProfile != nil && p.DomainProfile.Kind == "drama-agents-v1" {
		fresh, e = freezeProduction(ctx, tx, p.Scope, t.Spec)
	} else {
		fresh, e = a.Repo.freezeProduction(ctx, tx, p.Scope, t.Spec)
	}
	if current.Generation != t.Generation || current.RunID != t.RunID || current.Control != "" || e != nil || !sameProductionSource(fresh, t.Frozen) {
		artifact.Disposition = "retained_previous_direction"
	}
	if p.DomainProfile != nil && p.DomainProfile.Kind == "drama-agents-v1" {
		metadata, deleted, err := DramaMemoryTombstoneReportTx(ctx, tx, t.ID, t.Generation)
		if err != nil {
			return out, err
		}
		if deleted {
			artifact.Report = metadata
			artifact.Refs = nil
			code := "KNOWLEDGE_PAYLOAD_DELETED"
			if memoryDeleted, _ := metadata["memoryPayloadDeleted"].(bool); memoryDeleted {
				code = "MEMORY_FORGOTTEN"
			}
			artifact.Checks = []string{code}
			artifact.ContractPassed = false
			artifact.Disposition = "retained_previous_direction"
			reason = code + ": 原上下文已撤回，仅保留操作身份与费用回执"
		}
	}
	if e = insertProductionArtifact(ctx, tx, t, artifact); e != nil {
		return out, e
	}
	if p.DomainProfile != nil && p.DomainProfile.Kind == "drama-agents-v1" && artifact.ContractPassed && artifact.Disposition == "delivered" {
		var raw []byte
		if e = tx.QueryRow(ctx, `SELECT binding FROM drama_agent_task_bindings WHERE task_id=$1 AND generation=$2`, t.ID, t.Generation).Scan(&raw); e != nil {
			return out, e
		}
		var binding DramaTaskBinding
		if e = json.Unmarshal(raw, &binding); e != nil {
			return out, e
		}
		if _, e = a.Repo.RecordDramaFindingsTx(ctx, tx, binding, artifact.ID, marshal(artifact.Report)); e != nil {
			return out, e
		}
	}
	if current.Generation == t.Generation && current.RunID == t.RunID && current.Control == "" {
		state := "failed"
		if artifact.ContractPassed {
			state = "delivered"
			if !t.Spec.RequiresReview && artifact.Disposition == "delivered" {
				state = "accepted"
			}
		}
		if artifact.Disposition != "delivered" {
			state = "blocked"
			if !dramaAuthorityBlocked {
				reason = "SOURCE_REVISION_CONFLICT: 旧来源产物已保留，需重新核对"
			}
		}
		if _, e = tx.Exec(ctx, `UPDATE production_tasks SET state=$2,reason=$3,revision=revision+1,updated_at=now() WHERE id=$1`, t.ID, state, reason); e != nil {
			return out, e
		}
		if state == "accepted" {
			if _, e = tx.Exec(ctx, `UPDATE production_artifacts SET disposition='accepted' WHERE task_id=$1 AND generation=$2`, t.ID, t.Generation); e != nil {
				return out, e
			}
		}
	}
	runState := Succeeded
	if !artifact.ContractPassed {
		runState = Failed
	}
	if t.Spec.Recipe == productVisualRenderRecipe && (current.Control == "cancel" || p.Control == "cancel") {
		runState = Cancelled
	}
	if e = productionRunState(ctx, tx, t.RunID, runState, reason); e != nil {
		return out, e
	}
	// Provider receipts retain their original outcome, usage and request ID.
	// Artifact validation belongs to production_artifacts, not a replacement
	// provider result. Local recipes have no external accounting receipt.
	if !strings.HasPrefix(t.Spec.Recipe, "provider.") {
		localResult := productionResult(artifact.Refs)
		if t.Spec.Recipe == productVisualRenderRecipe && (!artifact.ContractPassed || artifact.Disposition != "delivered") {
			localResult.Outcome = "confirmed_failed"
		}
		if _, e = tx.Exec(ctx, `UPDATE runtime_runs SET result=$2 WHERE id=$1`, t.RunID, marshal(localResult)); e != nil {
			return out, e
		}
	}
	if t.Spec.Recipe == productVisualRenderRecipe {
		if e = a.ProductVisualLocal.recordMethodRenderedOutputTx(ctx, tx, p, current, artifact); e != nil {
			return out, e
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	return out, nil
}
func (a *Activities) ProductionExecuteLocal(ctx context.Context, in ProductionDispatch) (ProductionTick, error) {
	if in.Domain != nil && in.Domain.Kind == domain.SeriesAdaptationProfileV1 {
		if e := validateProductionDomainDispatch(in); e != nil {
			return ProductionTick{}, e
		}
		return a.executeSeriesLocal(ctx, in)
	}
	if in.Domain != nil {
		if e := validateProductionDomainDispatch(in); e != nil {
			return ProductionTick{}, e
		}
		if in.Domain.Kind == domain.LongVideoMethodProfileV1 && in.ExecutionKind == "local-recipe" {
			return a.executeLongVideoCover(ctx, in)
		}
		if in.Domain.Kind == domain.InterviewMethodProfileV1 && in.ExecutionKind == "local-recipe" {
			return a.executeInterviewCover(ctx, in)
		}
		return ProductionTick{}, invocationError("PRODUCTION_DOMAIN_DISPATCH_INVALID", "领域子运行须交原Creative执行器，不使用旧本地任务身份")
	}
	t, e := a.Repo.ProductionTask(ctx, in.TaskID)
	if e != nil {
		return ProductionTick{}, e
	}
	if t.RunID != in.RunID || t.Generation != in.Generation {
		return ProductionTick{Done: true}, nil
	}
	run, e := a.Repo.Get(ctx, in.RunID)
	if e != nil {
		return ProductionTick{}, e
	}
	var exists bool
	if e = a.Repo.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_artifacts WHERE task_id=$1 AND generation=$2)`, t.ID, t.Generation).Scan(&exists); e != nil {
		return ProductionTick{}, e
	}
	if exists {
		return ProductionTick{Done: true}, nil
	}
	if t.Spec.Recipe == productVisualRenderRecipe {
		return a.executeProductVisualLocal(ctx, t, run)
	}
	if t.Spec.Recipe == referenceVideoRecipe {
		return a.executeReferenceVideoLocal(ctx, t, run)
	}
	if t.Spec.Recipe == referenceVideoBoundaryRecipe {
		return a.executeReferenceBoundaryLocal(ctx, t, run)
	}
	artifact := ProductionArtifact{ID: uuid.NewString(), Kind: t.Spec.Recipe, SourceRevision: t.Frozen.ObjectRevision, Disposition: "delivered", Report: map[string]any{"execution": "deterministic_local_tool", "modelCalls": 0}}
	fail := func(err error) (ProductionTick, error) {
		artifact.Report["error"] = err.Error()
		return a.settleProduction(ctx, t, artifact, err.Error())
	}
	if e = a.guard(ctx, run); e != nil {
		return fail(e)
	}
	if e = a.Repo.CheckProductionAdmission(ctx, run); e != nil {
		return fail(e)
	}
	if e = a.Repo.checkBrief(ctx, run); e != nil {
		return fail(e)
	}
	if a.Repo.Expired(run) {
		return fail(errors.New("TASK_DEADLINE_REACHED"))
	}
	if _, e = a.Repo.Transition(ctx, run.ID, Running, ""); e != nil {
		return ProductionTick{}, e
	}
	switch t.Spec.Recipe {
	case "text.prepare":
		if strings.TrimSpace(t.Frozen.Content) == "" {
			return fail(errors.New("TEXT_SOURCE_REQUIRED: 目标没有可整理的实际文稿"))
		}
		if len(t.Frozen.Content) > 96000 {
			return fail(errors.New("TEXT_SOURCE_TOO_LARGE: local recipe limit is 96000 UTF-8 bytes"))
		}
		if a.Sink == nil {
			return fail(errors.New("ARTIFACT_SINK_UNAVAILABLE"))
		}
		// This recipe freezes and packages existing text. It never claims authored
		// rewriting, summarizes away no source material, and makes no provider call.
		ref, err := a.Sink(ctx, run, run.ID+"-production-text", gateway.Artifact{Name: t.Frozen.Title + "-文稿候选.md", MIME: "text/markdown", Data: []byte(t.Frozen.Content), Provenance: map[string]any{"execution": "deterministic_local_tool", "recipe": t.Spec.Recipe, "taskId": t.ID, "generation": t.Generation, "sourceObjectRevision": t.Frozen.ObjectRevision}})
		if err != nil {
			return fail(err)
		}
		artifact.Refs = []string{ref}
		artifact.Checks, e = checkProductionRefs(ctx, a.Repo.Pool, run.Scope, t.Spec, artifact.Refs)
		if e != nil {
			return fail(e)
		}
	case "asset.inspect":
		if t.Spec.SourceAssetID == "" || t.Frozen.Asset == nil {
			return fail(errors.New("ASSET_SOURCE_REQUIRED: 请选择该对象的实际素材"))
		}
		if a.LoadAsset == nil {
			return fail(errors.New("ASSET_LOADER_UNAVAILABLE"))
		}
		bytes, err := a.LoadAsset(ctx, run.Scope, t.Spec.SourceAssetID)
		if err != nil {
			return fail(err)
		}
		hash := sha256.Sum256(bytes)
		actual := hex.EncodeToString(hash[:])
		expected, _ := t.Frozen.Asset["sha256"].(string)
		size, _ := t.Frozen.Asset["size"].(float64)
		artifact.Refs = []string{"asset:" + t.Spec.SourceAssetID}
		artifact.Report["sha256"] = actual
		artifact.Report["sizeBytes"] = len(bytes)
		artifact.Report["detectedMIME"] = http.DetectContentType(bytes)
		artifact.Report["registeredMIME"] = t.Frozen.Asset["mime_type"]
		if actual != expected || int64(len(bytes)) != int64(size) {
			return fail(errors.New("ASSET_INTEGRITY_FAILED: bytes differ from frozen asset registration"))
		}
		artifact.Checks = []string{"authorized_actual_asset_bytes", "sha256_matches_registration", "size_matches_registration", "media_type_reported_no_aesthetic_claim"}
	default:
		return fail(fmt.Errorf("LOCAL_RECIPE_UNSUPPORTED: %s", t.Spec.Recipe))
	}
	if e = a.guard(ctx, run); e != nil {
		return fail(e)
	}
	artifact.ContractPassed = true
	return a.settleProduction(ctx, t, artifact, "")
}
