package harness

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/drama"
)

type dramaProductionAdapter struct{ a *Activities }

func (s dramaProductionAdapter) reconcile(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionTickInput) (ProductionTick, error) {
	if p.DomainProfile == nil || p.DomainProfile.Kind != drama.Profile || p.DomainProfile.InvocationID != p.ID {
		return ProductionTick{}, invocationError("DRAMA_BINDING_INVALID", "原领域计划标记无法核对")
	}
	var exists bool
	if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM drama_agent_plan_bindings WHERE plan_id=$1)`, p.ID).Scan(&exists); e != nil {
		return ProductionTick{}, e
	}
	if !exists {
		return ProductionTick{}, invocationError("DRAMA_BINDING_INVALID", "原领域准入记录缺失")
	}
	return s.a.reconcileProductionTasksTx(ctx, tx, p, in)
}
func (s dramaProductionAdapter) finish(ctx context.Context, in ProductionDispatch) (ProductionTick, error) {
	return s.finishRun(ctx, in, false)
}
func (s dramaProductionAdapter) childFailed(ctx context.Context, in ProductionDispatch) error {
	_, e := s.finishRun(ctx, in, true)
	return e
}
func (s dramaProductionAdapter) finishRun(ctx context.Context, in ProductionDispatch, failed bool) (ProductionTick, error) {
	run, e := s.a.Repo.Get(ctx, in.RunID)
	if e != nil {
		return ProductionTick{}, e
	}
	if run.ProductionDomain == nil || in.Domain == nil || run.ProductionDomain.Kind != drama.Profile || run.ProductionDomain.ItemID != in.TaskID || run.ProductionDomain.Generation != in.Generation || in.Domain.InvocationID != run.ProductionDomain.InvocationID || in.Domain.OperationID != run.ProductionDomain.OperationID || in.Domain.ItemID != run.ProductionDomain.ItemID || in.Domain.Kind != run.ProductionDomain.Kind {
		return ProductionTick{}, invocationError("DRAMA_BINDING_INVALID", "原任务派发身份不同")
	}
	if pending, err := invocationUnresolved(ctx, s.a.Repo.Pool, run.ID); err != nil {
		return ProductionTick{}, err
	} else if pending || run.State == WaitingExternal || run.State == Interrupted {
		return ProductionTick{}, invocationError("DRAMA_ORIGINAL_UNRESOLVED", "原任务仍有未核明请求，仅回读原身份")
	}
	current, e := s.a.Repo.ProductionTask(ctx, in.TaskID)
	if e != nil {
		return ProductionTick{}, e
	}
	old := current
	old.Generation = in.Generation
	old.RunID = in.RunID
	var spec, frozen, rawBinding []byte
	if e = s.a.Repo.Pool.QueryRow(ctx, `SELECT g.spec,g.frozen,b.binding FROM production_task_runs g JOIN drama_agent_task_bindings b ON b.task_id=g.task_id AND b.generation=g.generation WHERE g.task_id=$1 AND g.generation=$2 AND g.run_id=$3`, in.TaskID, in.Generation, in.RunID).Scan(&spec, &frozen, &rawBinding); e != nil {
		return ProductionTick{}, e
	}
	if e = json.Unmarshal(spec, &old.Spec); e != nil {
		return ProductionTick{}, e
	}
	if e = json.Unmarshal(frozen, &old.Frozen); e != nil {
		return ProductionTick{}, e
	}
	var b DramaTaskBinding
	if e = json.Unmarshal(rawBinding, &b); e != nil {
		return ProductionTick{}, e
	}
	if b.MemoryPayloadDeleted || b.KnowledgePayloadDeleted {
		metadata := map[string]any{"taskId": in.TaskID, "generation": in.Generation, "runId": in.RunID, "payloadDeleted": true}
		if b.MemoryPayloadDeleted {
			metadata["memoryPayloadDeleted"] = true
		}
		if b.KnowledgePayloadDeleted {
			metadata["knowledgePayloadDeleted"] = true
		}
		code := "KNOWLEDGE_PAYLOAD_DELETED"
		if b.MemoryPayloadDeleted {
			code = "MEMORY_FORGOTTEN"
		}
		artifact := ProductionArtifact{ID: dramaStoreID(in.TaskID, "artifact", in.RunID), Kind: "drama.role.result", Report: metadata, Checks: []string{code}, ContractPassed: false, SourceRevision: old.Frozen.ObjectRevision, Disposition: "retained_previous_direction"}
		return s.a.settleProduction(ctx, old, artifact, code+": 原任务只保留身份与费用记录")
	}
	var report map[string]any
	passed := !failed && run.State == Succeeded && drama.ValidatePayload(b.TaskType, []byte(run.Result.Text)) == nil
	if passed {
		if e = json.Unmarshal([]byte(run.Result.Text), &report); e != nil {
			return ProductionTick{}, e
		}
		if report["inputDigest"] != b.InputDigest {
			passed = false
		}
	}
	if report == nil {
		report = map[string]any{"failure": run.Reason, "taskType": b.TaskType, "quality": "not_assessed"}
	}
	artifact := ProductionArtifact{ID: dramaStoreID(in.TaskID, "artifact", strings.Join([]string{in.RunID}, "")), Kind: "drama.role.result", Report: report, Checks: []string{"strict_role_result_schema", "frozen_input_digest", "candidate_only_not_adopted"}, ContractPassed: passed, SourceRevision: old.Frozen.ObjectRevision, Disposition: "delivered"}
	// Original failed/paused outcomes remain unresolved until the original Run can finish.
	if !passed && run.State != Failed && run.State != Cancelled && !failed {
		return ProductionTick{}, invocationError("DRAMA_RESULT_PENDING", "原岗位尚未形成完整最终候选")
	}
	tick, e := s.a.settleProduction(ctx, old, artifact, run.Reason)
	if e != nil {
		return tick, e
	}

	return tick, nil
}

func (r *Repository) checkDramaSourcesTx(ctx context.Context, tx pgx.Tx, run Run, b DramaTaskBinding) error {
	if b.WritingPlan != nil {
		if len(run.Scope.ObjectIDs) != 1 {
			return invocationError("DRAMA_SCOPE_DENIED", "方案上下文须对应原唯一目标")
		}
		if err := validateWritingPlanPinTx(ctx, tx, run.Scope, run.ProductionDomain.InvocationID, run.Scope.ObjectIDs[0], b.WritingPlan); err != nil {
			return err
		}
	}
	if err := CheckDramaMemoryStateTx(ctx, tx, b.TaskID, b.Generation); err != nil {
		return err
	}
	if len(run.Scope.ObjectIDs) != 1 {
		return invocationError("DRAMA_SCOPE_DENIED", "制作记忆必须对应原目标")
	}
	if err := ValidateDramaMemorySelectionsTx(ctx, tx, run.Scope, run.Scope.ObjectIDs[0], run.Goal, b.MemorySelections, b.CreativeTeam); err != nil {
		return err
	}
	if err := ValidateDramaKnowledgeSelectionsTx(ctx, tx, run.Scope, run.Scope.ObjectIDs[0], b.TaskType, run.Goal, b.KnowledgeSelections, b.CreativeTeam); err != nil {
		return err
	}
	if err := CheckDramaKnowledgeStateTx(ctx, tx, b.TaskID, b.Generation); err != nil {
		return err
	}
	if e := checkCreativeTeamBindingTx(ctx, tx, run.Scope.WorkspaceID, b); e != nil {
		return e
	}
	task, e := scanProductionTask(tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE id=$1`, b.TaskID))
	if e != nil {
		return e
	}
	if e := r.checkStorySeriesContextTx(ctx, tx, run.Scope, task.Spec.TargetObjectID, b.StorySeries); e != nil {
		return e
	}
	fresh, resources, e := dramaTaskSourceResourcesTx(ctx, tx, run.Scope, task.Spec.TargetObjectID, task.Frozen.ObjectRevision, b.TaskType, dramaSpecialtySelectionFor(b))
	if e != nil {
		return e
	}
	if !sameProductionSource(fresh, task.Frozen) {
		return invocationError("DRAMA_SOURCE_CONFLICT", "正文或保护项已换版，旧回执仍保留")
	}
	if len(b.Resources) == 0 || dramaHash(resources[0]) != dramaHash(b.Resources[0]) {
		return invocationError("DRAMA_SOURCE_CONFLICT", "固定正文或结构化剧本已换版")
	}
	for _, res := range b.Resources {
		if res.Kind == "professional_previous" {
			if err := professionalPreviousSourceTx(ctx, tx, run.ProductionDomain.InvocationID, b, res); err != nil {
				return err
			}
		}
		if res.Kind == "drama_finding" {
			var raw []byte
			var resolved bool
			if e = tx.QueryRow(ctx, `SELECT finding,EXISTS(SELECT 1 FROM drama_agent_finding_reviews WHERE finding_id=f.id AND NOT(reviewer_task_id=$2 AND reviewer_generation=$3)) FROM drama_agent_findings f WHERE id=$1`, res.ID, b.TaskID, b.Generation).Scan(&raw, &resolved); e != nil || resolved || dramaHash(json.RawMessage(raw)) != res.Digest {
				return invocationError("DRAMA_REWORK_STALE", "原返工问题已换版或已有复验决定")
			}
		}
		if res.Kind == "production_artifact" {
			var raw []byte
			var gen int
			var disposition string
			e = tx.QueryRow(ctx, `SELECT a.report,t.generation,a.disposition FROM production_artifacts a JOIN production_tasks t ON t.id=a.task_id WHERE a.id=$1 AND t.plan_id=$2 AND a.generation=t.generation AND a.contract_passed`, res.ID, run.ProductionDomain.InvocationID).Scan(&raw, &gen, &disposition)
			if e != nil || int64(gen) != res.Revision || dramaHash(json.RawMessage(raw)) != res.Digest || disposition == "retained_previous_direction" {
				return invocationError("DRAMA_CANDIDATE_STALE", "受审候选已换代或失效")
			}
		}
	}
	return nil
}
func (r *Repository) checkDramaRunTx(ctx context.Context, tx pgx.Tx, run Run) error {
	b, e := r.dramaContextTx(ctx, tx, run)
	if e != nil {
		return e
	}
	p, e := lockProduction(ctx, tx, run.ProductionDomain.InvocationID)
	if e != nil {
		return e
	}
	t, e := scanProductionTask(tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE id=$1`, b.TaskID))
	if e != nil {
		return e
	}
	expected := dramaChildRun(p, t, b)
	if !reflect.DeepEqual(run.Scope, expected.Scope) || !reflect.DeepEqual(run.Budget, expected.Budget) || !reflect.DeepEqual(run.ProductionDomain, expected.ProductionDomain) || run.Goal != expected.Goal || run.SessionID != expected.SessionID || run.Modality != "text" || run.Mode != "discuss" || run.ContextPolicy != nil || !reflect.DeepEqual(run.Prompt, PromptDefinition{}) || run.Method != nil || run.SkillRef != "" || run.CanvasAgent != nil || run.PersonalAgent != nil || run.Brief != nil {
		return invocationError("DRAMA_BINDING_INVALID", "原运行合同、工具、范围或预算不能被替换")
	}
	if e = r.checkDramaSourcesTx(ctx, tx, run, b); e != nil {
		return e
	}
	return CheckDramaHandoffsTx(ctx, tx, b)
}
func (r *Repository) checkDramaTaskDispatchTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, t ProductionTask) error {
	run, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, t.RunID))
	if e != nil {
		return e
	}
	return r.checkDramaRunTx(ctx, tx, run)
}
func (r *Repository) checkDramaRun(ctx context.Context, run Run) error {
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = r.checkDramaRunTx(ctx, tx, run); e != nil {
		return e
	}
	return tx.Commit(ctx)
}

func (r *Repository) checkDramaInputSourceTx(ctx context.Context, tx pgx.Tx, t ProductionTask) error {
	var raw []byte
	if e := tx.QueryRow(ctx, `SELECT binding FROM drama_agent_task_bindings WHERE task_id=$1 AND generation=$2`, t.ID, t.Generation).Scan(&raw); e != nil {
		return e
	}
	var binding DramaTaskBinding
	if e := json.Unmarshal(raw, &binding); e != nil {
		return e
	}
	run, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, t.RunID))
	if e != nil {
		return e
	}
	return r.checkDramaSourcesTx(ctx, tx, run, binding)
}

// A domain command can accept a task contract, never adopt its prose/media.
func (r *Repository) DramaAcceptTask(ctx context.Context, scope Scope, planID, taskID, command string, planRevision, taskRevision int64) (ProductionPlan, error) {
	if _, e := uuid.Parse(command); e != nil {
		return ProductionPlan{}, e
	}
	p, e := r.Production(ctx, planID)
	if e != nil {
		return p, e
	}
	if e = dramaPlanOwner(p, scope); e != nil {
		return p, e
	}
	in := ProductionInput{MessageID: command, PlanID: planID, ActorID: scope.ActorID, Kind: "accept", TaskIDs: []string{taskID}, ExpectedPlanRevision: planRevision, ExpectedTaskRevisions: map[string]int64{taskID: taskRevision}}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return p, e
	}
	defer tx.Rollback(ctx)
	p, e = r.acceptProductionInputTx(ctx, tx, in, true)
	if e != nil {
		return p, e
	}
	if e = tx.Commit(ctx); e != nil {
		return p, e
	}
	return r.Production(ctx, planID)
}
