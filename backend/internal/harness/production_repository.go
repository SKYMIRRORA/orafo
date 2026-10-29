package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/gateway"
)

func productionAuthority(ctx context.Context, q branchQuery, scope Scope, actor string, write bool) error {
	var role string
	e := q.QueryRow(ctx, `SELECT m.role FROM memberships m JOIN projects p ON p.workspace_id=m.workspace_id WHERE m.workspace_id::text=$1 AND m.user_id::text=$2 AND p.id::text=$3 AND m.disabled_at IS NULL AND p.status<>'archived'`, scope.WorkspaceID, actor, scope.ProjectID).Scan(&role)
	if errors.Is(e, pgx.ErrNoRows) || (e == nil && write && role != "owner" && role != "editor") {
		return &RuntimeError{"AUTH_REVOKED", "需要当前项目中有效的制作权限；已登记产物继续保留"}
	}
	if e != nil {
		return e
	}
	return validateBranch(ctx, q, Scope{WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, BranchID: scope.BranchID}, false)
}
func freezeProduction(ctx context.Context, q branchQuery, scope Scope, spec ProductionTaskSpec) (ProductionFrozen, error) {
	v := ProductionFrozen{Properties: map[string]any{}, Constraints: []map[string]any{}, CapturedAt: time.Now().UTC()}
	var properties, constraints []byte
	e := q.QueryRow(ctx, `SELECT id,revision,title,type,content,properties FROM creative_entities WHERE id::text=$1 AND workspace_id::text=$2 AND project_id::text=$3 AND branch_id::text=$4`, spec.TargetObjectID, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&v.ObjectID, &v.ObjectRevision, &v.Title, &v.Type, &v.Content, &properties)
	if errors.Is(e, pgx.ErrNoRows) {
		return v, &RuntimeError{"TASK_SCOPE_MISMATCH", "任务目标不属于当前项目/方案，或已经删除"}
	}
	if e != nil {
		return v, e
	}
	if e = json.Unmarshal(properties, &v.Properties); e != nil {
		return v, e
	}
	e = q.QueryRow(ctx, `SELECT COALESCE(jsonb_agg(to_jsonb(c) ORDER BY c.id),'[]') FROM constraints c WHERE workspace_id::text=$1 AND project_id::text=$2 AND branch_id::text=$3 AND entity_id::text=$4 AND enabled`, scope.WorkspaceID, scope.ProjectID, scope.BranchID, spec.TargetObjectID).Scan(&constraints)
	if e != nil {
		return v, e
	}
	if e = json.Unmarshal(constraints, &v.Constraints); e != nil {
		return v, e
	}
	if spec.SourceAssetID != "" {
		var asset []byte
		e = q.QueryRow(ctx, `SELECT to_jsonb(a) FROM assets a WHERE id::text=$1 AND workspace_id::text=$2 AND project_id::text=$3 AND EXISTS(SELECT 1 FROM takes t WHERE t.asset_id=a.id AND t.entity_id::text=$4 AND t.branch_id::text=$5)`, spec.SourceAssetID, scope.WorkspaceID, scope.ProjectID, spec.TargetObjectID, scope.BranchID).Scan(&asset)
		if e != nil {
			return v, &RuntimeError{"TASK_ASSET_SCOPE_MISMATCH", "输入素材必须属于指定对象和方案的真实候选"}
		}
		if e = json.Unmarshal(asset, &v.Asset); e != nil {
			return v, e
		}
		delete(v.Asset, "storage_key")
	}
	return v, nil
}
func productionChildRun(plan ProductionPlan, task ProductionTask) Run {
	scope := plan.Scope
	scope.ObjectIDs = []string{task.Spec.TargetObjectID}
	scope.AllowedTools = []string{}
	scope.AllowGeneration = strings.HasPrefix(task.Spec.Recipe, "provider.")
	modality := "text"
	if task.Spec.Recipe == "provider.image" {
		modality = "image"
	}
	goal := task.Spec.Goal + "\n\n固定来源对象：" + task.Frozen.Title + fmt.Sprintf("（版本 %d）\n", task.Frozen.ObjectRevision) + task.Frozen.Content
	if len(task.Frozen.Constraints) > 0 {
		goal += "\n必须保留的项目约束：" + string(marshal(task.Frozen.Constraints))
	}
	return Run{Size: task.Spec.Size, ID: task.RunID, SessionID: uuid.NewString(), Scope: scope, Goal: goal, Modality: modality, Mode: "delegate", State: Queued, Revision: 1, PlanRevision: plan.Revision, Budget: task.Spec.Budget, ProductionTaskID: task.ID, ProductionGeneration: task.Generation, Brief: task.Frozen.Brief, Prompt: PromptDefinition{ID: "production-" + task.Spec.RoleID, Version: 1, Sections: []Section{{ID: "specialist-output-contract", Role: "system", Content: "Deliver only a candidate for this frozen target. No adoption or modifications to other objects are authorized. Output contract: " + roleContract(task.Spec.RoleID), Revision: 1, Trusted: true, Required: true}}}}
}

// Invocation targets are output locations, not implicit source material. Keep
// their identity/revision in the durable envelope and explicit guards while
// preserving ordinary plans. Routing metadata is not creative input.
func productionProviderChildRun(ctx context.Context, tx pgx.Tx, plan ProductionPlan, task ProductionTask) (Run, error) {
	run := productionChildRun(plan, task)
	invocation, err := invocationPlan(ctx, tx, plan.ID)
	if err != nil {
		return Run{}, err
	}
	if invocation {
		run.Goal = task.Spec.Goal
		if run.Modality == "text" {
			run.Prompt.Sections = append(run.Prompt.Sections, Section{ID: "invocation-candidate-output", Role: "system", Content: "只输出作品候选正文，格式遵循本次方法的输出合同。系统的保存位置、对象或任务编号、版本和审核流程只是运行记录，不属于正文；不要抄写这些记录，不要追加保存位置、制作过程或自述说明。作者明确要求写入作品的编号或格式仍需保留。当前内容始终待作者审看，不能声称已经冻结、审核通过或采用，也不能声称已完成后续制作。", Revision: 1, Trusted: true, Required: true})
		}
		if len(task.Frozen.Constraints) > 0 {
			run.Goal += "\n必须保留的项目约束：" + string(marshal(task.Frozen.Constraints))
		}
	}
	return run, nil
}

func (r *Repository) freezeProduction(ctx context.Context, q branchQuery, scope Scope, spec ProductionTaskSpec) (ProductionFrozen, error) {
	frozen, e := freezeProduction(ctx, q, scope, spec)
	if e != nil {
		return frozen, e
	}
	// These roles have a dedicated, immutable multi-resource context. A live
	// project Brief is never silently added to their source contract.
	if spec.RoleID == "episode_writer" || spec.RoleID == "script_reviewer" {
		return frozen, nil
	}
	scope.ObjectIDs = []string{spec.TargetObjectID}
	frozen.Brief, e = r.freezeBrief(ctx, scope)
	return frozen, e
}

func sameProductionSource(a, b ProductionFrozen) bool {
	if a.ObjectRevision != b.ObjectRevision || !reflect.DeepEqual(a.Constraints, b.Constraints) {
		return false
	}
	if a.Brief == nil || b.Brief == nil {
		return a.Brief == nil && b.Brief == nil
	}
	return a.Brief.Ready && b.Brief.Ready && reflect.DeepEqual(a.Brief.Revisions, b.Brief.Revisions)
}
func insertProductionRun(ctx context.Context, tx pgx.Tx, run Run) error {
	if e := rejectTextRunIDReuse(ctx, tx, run.ID); e != nil {
		return e
	}
	if e := checkProjectProduction(ctx, tx, run.Scope); e != nil {
		return e
	}
	_, e := tx.Exec(ctx, `INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,plan_revision,data) VALUES($1,$2,$3,$4,$5,'queued',$6,$7)`, run.ID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.ActorID, run.SessionID, run.PlanRevision, marshal(run))
	if e != nil {
		return e
	}
	return appendEvent(ctx, tx, run.ID, "run.accepted", map[string]any{"scope": run.Scope, "mode": run.Mode, "taskId": run.ProductionTaskID, "generation": run.ProductionGeneration, "budget": run.Budget})
}
func (r *Repository) CreateProduction(ctx context.Context, id string, scope Scope, spec ProductionSpec) (ProductionPlan, error) {
	if _, e := uuid.Parse(id); e != nil {
		return ProductionPlan{}, &RuntimeError{"PLAN_ID_INVALID", "创建计划需要稳定的 UUID requestId"}
	}
	if e := spec.Validate(); e != nil {
		return ProductionPlan{}, e
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return ProductionPlan{}, e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "production:"+id); e != nil {
		return ProductionPlan{}, e
	}
	if e = productionAuthority(ctx, tx, scope, scope.ActorID, true); e != nil {
		return ProductionPlan{}, e
	}
	var invocationIDOwned bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM research_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM comic_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM long_video_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM interview_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM reference_video_admissions WHERE operation_id=$1 UNION ALL SELECT 1 FROM product_visual_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM skill_invocation_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM character_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM story_method_invocation_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM narration_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM series_adaptation_admissions WHERE invocation_id=$1)`, id).Scan(&invocationIDOwned); e != nil {
		return ProductionPlan{}, e
	}
	if invocationIDOwned {
		return ProductionPlan{}, invocationError("METHOD_INVOCATION_ID_CONFLICT", "这个身份已有固定方法记录，请从原方法入口核对")
	}
	var oldSpec []byte
	var oldActor, oldWorkspace, oldProject, oldBranch string
	e = tx.QueryRow(ctx, `SELECT v.spec,p.actor_id,p.workspace_id,p.project_id,p.branch_id FROM production_plans p JOIN production_plan_revisions v ON v.plan_id=p.id AND v.revision=1 WHERE p.id=$1`, id).Scan(&oldSpec, &oldActor, &oldWorkspace, &oldProject, &oldBranch)
	if e == nil {
		var old ProductionSpec
		json.Unmarshal(oldSpec, &old)
		if string(marshal(old)) != string(marshal(spec)) || oldActor != scope.ActorID || oldWorkspace != scope.WorkspaceID || oldProject != scope.ProjectID || oldBranch != scope.BranchID {
			return ProductionPlan{}, &RuntimeError{"PLAN_IDEMPOTENCY_CONFLICT", "同一 requestId 不能创建不同计划"}
		}
		_ = tx.Rollback(ctx)
		return r.Production(ctx, id)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return ProductionPlan{}, e
	}
	plan, e := r.createProductionTx(ctx, tx, id, scope, spec)
	if e != nil {
		return plan, e
	}
	if e = tx.Commit(ctx); e != nil {
		return plan, e
	}
	return r.Production(ctx, id)
}

// Caller holds the original production lock and authority checks. Invocation
// admission reuses this transaction primitive so metadata cannot lag the outbox.
func (r *Repository) createProductionTx(ctx context.Context, tx pgx.Tx, id string, scope Scope, spec ProductionSpec) (ProductionPlan, error) {
	plan := ProductionPlan{ID: id, RunID: uuid.NewString(), Revision: 1, Scope: scope, Spec: spec, Tasks: []ProductionTask{}}
	var e error
	allowed := map[string]bool{}
	for _, object := range scope.ObjectIDs {
		allowed[object] = true
	}
	if len(allowed) == 0 {
		return plan, &RuntimeError{"PLAN_SCOPE_EMPTY", "请选择明确的创作对象"}
	}
	parent := Run{ID: plan.RunID, SessionID: uuid.NewString(), Scope: scope, Goal: spec.Goal, Modality: "coordination", Mode: "delegated", State: Queued, Revision: 1, PlanRevision: 1, Budget: spec.Budget}
	if e = insertProductionRun(ctx, tx, parent); e != nil {
		return plan, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO production_plans(id,run_id,workspace_id,project_id,branch_id,actor_id,spec) VALUES($1,$2,$3,$4,$5,$6,$7)`, id, plan.RunID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, marshal(spec))
	if e != nil {
		return plan, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO production_plan_revisions(plan_id,revision,spec,actor_id,reason) VALUES($1,1,$2,$3,'initial authorized plan')`, id, marshal(spec), scope.ActorID)
	if e != nil {
		return plan, e
	}
	for _, taskSpec := range spec.Tasks {
		if !allowed[taskSpec.TargetObjectID] {
			return plan, &RuntimeError{"TASK_SCOPE_MISMATCH", "子任务不能扩大父计划的对象范围"}
		}
		frozen, err := r.freezeProduction(ctx, tx, scope, taskSpec)
		if err != nil {
			return plan, err
		}
		task := ProductionTask{ID: uuid.NewString(), PlanID: id, Revision: 1, Generation: 1, RunID: uuid.NewString(), State: "queued", Spec: taskSpec, Frozen: frozen}
		plan.Tasks = append(plan.Tasks, task)
		child, err := productionProviderChildRun(ctx, tx, plan, task)
		if err != nil {
			return plan, err
		}
		if e = insertProductionRun(ctx, tx, child); e != nil {
			return plan, e
		}
		_, e = tx.Exec(ctx, `INSERT INTO production_tasks(id,plan_id,local_id,run_id,spec,frozen) VALUES($1,$2,$3,$4,$5,$6)`, task.ID, id, taskSpec.LocalID, task.RunID, marshal(taskSpec), marshal(frozen))
		if e != nil {
			return plan, e
		}
		_, e = tx.Exec(ctx, `INSERT INTO production_task_runs(task_id,generation,run_id,plan_revision,spec,frozen) VALUES($1,1,$2,1,$3,$4)`, task.ID, task.RunID, marshal(taskSpec), marshal(frozen))
		if e != nil {
			return plan, e
		}
	}
	_, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind) VALUES($1,$2,'start')`, id, "orafo-plan-"+id)
	if e != nil {
		return plan, e
	}
	return plan, nil
}

const taskColumns = `id,plan_id,revision,generation,run_id,state,control,reason,spec,frozen,assignee_id,created_at,updated_at`

func scanProductionTask(row rowScanner) (ProductionTask, error) {
	var t ProductionTask
	var spec, frozen []byte
	e := row.Scan(&t.ID, &t.PlanID, &t.Revision, &t.Generation, &t.RunID, &t.State, &t.Control, &t.Reason, &spec, &frozen, &t.AssigneeID, &t.CreatedAt, &t.UpdatedAt)
	if e != nil {
		return t, e
	}
	if e = json.Unmarshal(spec, &t.Spec); e != nil {
		return t, e
	}
	e = json.Unmarshal(frozen, &t.Frozen)
	return t, e
}
func (r *Repository) ProductionTask(ctx context.Context, id string) (ProductionTask, error) {
	return scanProductionTask(r.Pool.QueryRow(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE id=$1`, id))
}
func scanProductionPlan(row rowScanner) (ProductionPlan, error) {
	var p ProductionPlan
	var spec []byte
	e := row.Scan(&p.ID, &p.RunID, &p.Revision, &p.Scope.WorkspaceID, &p.Scope.ProjectID, &p.Scope.BranchID, &p.Scope.ActorID, &p.Control, &spec, &p.State, &p.Reason, &p.CreatedAt)
	if e != nil {
		return p, e
	}
	e = json.Unmarshal(spec, &p.Spec)
	p.DomainProfile = p.Spec.DomainProfile
	p.Scope.ObjectIDs = []string{}
	seen := map[string]bool{}
	for _, task := range p.Spec.Tasks {
		if !seen[task.TargetObjectID] {
			p.Scope.ObjectIDs = append(p.Scope.ObjectIDs, task.TargetObjectID)
			seen[task.TargetObjectID] = true
		}
	}
	return p, e
}

const planColumns = `p.id,p.run_id,p.revision,p.workspace_id,p.project_id,p.branch_id,p.actor_id,p.control,p.spec,r.state,r.reason,p.created_at`

func (r *Repository) Production(ctx context.Context, id string) (ProductionPlan, error) {
	p, e := scanProductionPlan(r.Pool.QueryRow(ctx, `SELECT `+planColumns+` FROM production_plans p JOIN runtime_runs r ON r.id=p.run_id WHERE p.id=$1`, id))
	if e != nil {
		return p, e
	}
	p.Tasks = []ProductionTask{}
	rows, e := r.Pool.Query(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE plan_id=$1 ORDER BY created_at,id`, id)
	if e != nil {
		return p, e
	}
	for rows.Next() {
		t, err := scanProductionTask(rows)
		if err != nil {
			rows.Close()
			return p, err
		}
		p.Tasks = append(p.Tasks, t)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return p, e
	}
	p.Artifacts = []ProductionArtifact{}
	rows, e = r.Pool.Query(ctx, `SELECT a.id,a.task_id,a.generation,a.run_id,a.kind,a.refs,a.report,a.checks,a.contract_passed,a.source_revision,a.disposition,a.created_at FROM production_artifacts a JOIN production_tasks t ON t.id=a.task_id WHERE t.plan_id=$1 ORDER BY a.created_at,a.id`, id)
	if e != nil {
		return p, e
	}
	for rows.Next() {
		var a ProductionArtifact
		var refs, report, checks []byte
		if e = rows.Scan(&a.ID, &a.TaskID, &a.Generation, &a.RunID, &a.Kind, &refs, &report, &checks, &a.ContractPassed, &a.SourceRevision, &a.Disposition, &a.CreatedAt); e != nil {
			rows.Close()
			return p, e
		}
		json.Unmarshal(refs, &a.Refs)
		json.Unmarshal(report, &a.Report)
		json.Unmarshal(checks, &a.Checks)
		p.Artifacts = append(p.Artifacts, a)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return p, e
	}
	p.Inputs = []ProductionInput{}
	rows, e = r.Pool.Query(ctx, `SELECT payload,receipt,result,received_at,applied_at FROM production_inputs WHERE plan_id=$1 ORDER BY received_at,message_id`, id)
	if e != nil {
		return p, e
	}
	for rows.Next() {
		var in ProductionInput
		var data, result []byte
		var receipt string
		var received time.Time
		var applied *time.Time
		if e = rows.Scan(&data, &receipt, &result, &received, &applied); e != nil {
			rows.Close()
			return p, e
		}
		json.Unmarshal(data, &in)
		in.Receipt, in.ReceivedAt, in.AppliedAt = receipt, received, applied
		json.Unmarshal(result, &in.Result)
		p.Inputs = append(p.Inputs, in)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return p, e
	}
	p.Handoffs = []ProductionHandoff{}
	rows, e = r.Pool.Query(ctx, `SELECT h.id,h.task_id,h.generation,h.actor_id,h.package,h.status,h.created_at FROM production_handoffs h JOIN production_tasks t ON t.id=h.task_id WHERE t.plan_id=$1 ORDER BY h.created_at`, id)
	if e != nil {
		return p, e
	}
	for rows.Next() {
		var h ProductionHandoff
		var data []byte
		if e = rows.Scan(&h.ID, &h.TaskID, &h.Generation, &h.ActorID, &data, &h.Status, &h.CreatedAt); e != nil {
			rows.Close()
			return p, e
		}
		json.Unmarshal(data, &h.Package)
		p.Handoffs = append(p.Handoffs, h)
	}
	e = rows.Err()
	rows.Close()
	return p, e
}
func (r *Repository) CheckProductionAdmission(ctx context.Context, run Run) error {
	if isCollaborationRun(run) {
		return r.checkCollaborationRun(ctx, run)
	}
	if isDramaAgentRun(run) {
		return r.checkDramaRun(ctx, run)
	}
	if run.ProductionTaskID == "" {
		return nil
	}
	task, e := r.ProductionTask(ctx, run.ProductionTaskID)
	if e != nil {
		return e
	}
	plan, e := r.Production(ctx, task.PlanID)
	if e != nil {
		return e
	}
	if plan.Control != "" || task.Control != "" || task.RunID != run.ID || task.Generation != run.ProductionGeneration {
		return &RuntimeError{"PRODUCTION_CONTROL_PENDING", "任务已暂停、接管或被新计划替代；不再派发旧输入"}
	}
	if e = productionAuthority(ctx, r.Pool, plan.Scope, run.Scope.ActorID, true); e != nil {
		return e
	}
	if e = checkProjectProduction(ctx, r.Pool, plan.Scope); e != nil {
		return e
	}
	frozen, e := r.freezeProduction(ctx, r.Pool, run.Scope, task.Spec)
	if e != nil {
		return e
	}
	if !sameProductionSource(frozen, task.Frozen) {
		return &RuntimeError{"PRODUCTION_SOURCE_CONFLICT", "作品或保护项已有新版本，请核对后更新该任务输入"}
	}
	return nil
}
func productionResult(refs []string) gateway.Result {
	return gateway.Result{ArtifactRefs: refs, Outcome: "completed", UsageCertainty: "not_applicable"}
}
