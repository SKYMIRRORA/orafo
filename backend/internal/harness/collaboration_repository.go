package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/pricelist"
	"orafo/internal/sandbox"
)

func (r *Repository) PrepareCollaboration(ctx context.Context, scope Scope, in CollaborationRequest, model, configuration string, checkpoint json.RawMessage) (CollaborationPrepared, error) {
	var out CollaborationPrepared
	if e := in.validate(); e != nil {
		return out, e
	}
	if configuration == "" {
		return out, collaborationError("COLLABORATION_CONFIGURATION_UNAVAILABLE", "文字配置未固定")
	}
	scope.ProjectID, scope.BranchID = in.ProjectID, in.BranchID
	scope.ObjectIDs = []string{in.TargetObjectID}
	scope.AllowedTools = []string{}
	scope.AllowGeneration = false
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "collaboration-prepare:"+in.CommandID); e != nil {
		return out, e
	}
	if e = productionAuthority(ctx, tx, scope, scope.ActorID, true); e != nil {
		return out, e
	}
	hash := collaborationHash(struct {
		Scope   Scope
		Request CollaborationRequest
	}{scope, in})
	var oldhash string
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT request_hash,data FROM collaboration_prepares WHERE command_id=$1`, in.CommandID).Scan(&oldhash, &raw)
	if e == nil {
		if oldhash != hash {
			return out, collaborationError("COLLABORATION_COMMAND_CONFLICT", "准备编号已绑定另一请求")
		}
		e = json.Unmarshal(raw, &out)
		return out, e
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	frozen, e := freezeProduction(ctx, tx, scope, ProductionTaskSpec{TargetObjectID: in.TargetObjectID})
	if e != nil {
		return out, e
	}
	if frozen.ObjectRevision != in.ExpectedObjectRevision {
		return out, collaborationError("COLLABORATION_SOURCE_CONFLICT", "对象版本已变，请重新审阅固定输入")
	}
	sources, e := r.sandboxSourcesTx(ctx, tx, scope, in.Python.AssetIDs)
	if e != nil {
		return out, e
	}
	quote, e := collaborationQuote(model, in.Limits)
	if e != nil {
		return out, e
	}
	if in.CheckpointID != "" && len(checkpoint) == 0 {
		return out, collaborationError("COLLABORATION_CHECKPOINT_REQUIRED", "缺少实际工作区checkpoint快照")
	}
	out = CollaborationPrepared{CommandID: in.CommandID, ConfigurationID: configuration, Model: model, Scope: scope, Request: in, Source: frozen, AssetSources: sources, Checkpoint: checkpoint, CodeSHA256: sandbox.Sum([]byte(in.Python.Code)), Quote: quote, Roles: CollaborationRoles(), ApprovalRequired: true, CreatedAt: time.Now().UTC()}
	out.InputDigest = collaborationHash(out)
	_, e = tx.Exec(ctx, `INSERT INTO collaboration_prepares(command_id,workspace_id,project_id,branch_id,actor_id,request_hash,input_digest,data) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, in.CommandID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, hash, out.InputDigest, marshal(out))
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func collaborationPreparedTx(ctx context.Context, q branchQuery, id string) (CollaborationPrepared, error) {
	var out CollaborationPrepared
	var raw []byte
	e := q.QueryRow(ctx, `SELECT data FROM collaboration_prepares WHERE command_id=$1`, id).Scan(&raw)
	if e == nil {
		e = json.Unmarshal(raw, &out)
	}
	return out, e
}
func collaborationSameScope(a, b Scope) bool {
	return a.WorkspaceID == b.WorkspaceID && a.ProjectID == b.ProjectID && a.BranchID == b.BranchID && a.ActorID == b.ActorID
}
func (r *Repository) checkCollaborationSourceTx(ctx context.Context, tx pgx.Tx, p CollaborationPrepared) error {
	if e := productionAuthority(ctx, tx, p.Scope, p.Scope.ActorID, true); e != nil {
		return e
	}
	if e := checkProjectProduction(ctx, tx, p.Scope); e != nil {
		return e
	}
	if p.Request.CheckpointID != "" {
		var frozen struct {
			Checkpoint ExecutionCheckpoint `json:"checkpoint"`
		}
		if json.Unmarshal(p.Checkpoint, &frozen) != nil || frozen.Checkpoint.ID != p.Request.CheckpointID || frozen.Checkpoint.WorkspaceID != p.Request.WorkspaceID {
			return collaborationError("COLLABORATION_CHECKPOINT_INVALID", "固定checkpoint身份无法核对")
		}
		current, _, err := r.executionCheckpointTx(ctx, tx, p.Scope, p.Request.WorkspaceID, p.Request.CheckpointID)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(current, frozen.Checkpoint) {
			return collaborationError("COLLABORATION_CHECKPOINT_INVALID", "原checkpoint摘要、来源或环境已改变")
		}
		if _, err = r.checkpointFilesTx(ctx, tx, current); err != nil {
			return err
		}
	}
	var id string
	if e := tx.QueryRow(ctx, `SELECT id FROM creative_entities WHERE id::text=$1 AND workspace_id::text=$2 AND project_id::text=$3 AND branch_id::text=$4 FOR SHARE`, p.Source.ObjectID, p.Scope.WorkspaceID, p.Scope.ProjectID, p.Scope.BranchID).Scan(&id); e != nil {
		return e
	}
	current, e := freezeProduction(ctx, tx, p.Scope, ProductionTaskSpec{TargetObjectID: p.Source.ObjectID})
	if e != nil {
		return e
	}
	if !sameProductionSource(current, p.Source) || current.Content != p.Source.Content || !reflect.DeepEqual(current.Properties, p.Source.Properties) {
		return collaborationError("COLLABORATION_SOURCE_CONFLICT", "来源或约束已变，旧代次不能继续派发或发布成果")
	}
	sources, e := r.sandboxSourcesTx(ctx, tx, p.Scope, p.Request.Python.AssetIDs)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(sources, p.AssetSources) {
		return collaborationError("COLLABORATION_SOURCE_CONFLICT", "固定原件、来源代次或使用授权已变化")
	}
	return nil
}
func collaborationTaskRun(plan ProductionPlan, task ProductionTask, context CollaborationContext) Run {
	scope := plan.Scope
	scope.AllowGeneration = false
	scope.ObjectIDs = []string{task.Spec.TargetObjectID}
	scope.AllowedTools = collaborationRoleTools(task.Spec.RoleID, context.Prepared.Request.CheckpointID != "")
	return Run{ID: task.RunID, SessionID: uuid.NewString(), Scope: scope, Goal: task.Spec.Goal, Modality: "text", Mode: "discuss", State: Queued, Revision: 1, PlanRevision: plan.Revision, Budget: task.Spec.Budget, ProductionTaskID: task.ID, ProductionGeneration: task.Generation, ProductionDomain: &ProductionDomainRunV1{SchemaVersion: 1, Kind: CollaborationProfile, InvocationID: plan.ID, OperationID: task.RunID, ItemID: task.ID, Generation: task.Generation, SourceDigest: context.InputDigest}, Prompt: PromptDefinition{ID: CollaborationProfile, Version: 1}}
}
func collaborationContextDigest(c CollaborationContext) string {
	c.InputDigest = ""
	return collaborationHash(c)
}
func (r *Repository) AdmitCollaboration(ctx context.Context, scope Scope, in CollaborationAdmission, model, configuration string) (ProductionPlan, error) {
	var out ProductionPlan
	if _, e := uuid.Parse(in.CommandID); e != nil {
		return out, collaborationError("COLLABORATION_INPUT_INVALID", "准入需要稳定UUID")
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "production:"+in.CommandID); e != nil {
		return out, e
	}
	prepared, e := collaborationPreparedTx(ctx, tx, in.PrepareCommandID)
	if e != nil {
		return out, e
	}
	scope.ProjectID, scope.BranchID = prepared.Scope.ProjectID, prepared.Scope.BranchID
	if !collaborationSameScope(scope, prepared.Scope) {
		return out, pgx.ErrNoRows
	}
	var old []byte
	e = tx.QueryRow(ctx, `SELECT admitted FROM collaboration_plans WHERE plan_id=$1`, in.CommandID).Scan(&old)
	if e == nil {
		if !reflect.DeepEqual(json.RawMessage(old), json.RawMessage(marshal(in))) {
			var prev CollaborationAdmission
			if json.Unmarshal(old, &prev) != nil || !reflect.DeepEqual(prev, in) {
				return out, collaborationError("COLLABORATION_COMMAND_CONFLICT", "原计划编号已绑定不同批准")
			}
		}
		return r.Production(ctx, in.CommandID)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	quote, e := collaborationQuote(model, prepared.Request.Limits)
	if e != nil {
		return out, e
	}
	if prepared.ConfigurationID != configuration || prepared.Model != model || prepared.Quote.Digest != quote.Digest || in.ExpectedQuoteDigest != quote.Digest || in.ApproveMaxCredits != quote.MaxCredits || in.ExpectedInputDigest != prepared.InputDigest {
		return out, collaborationError("COLLABORATION_APPROVAL_REQUIRED", "模型、价目、费用上限或固定输入与批准不一致，请重新准备")
	}
	if e = r.checkCollaborationSourceTx(ctx, tx, prepared); e != nil {
		return out, e
	}
	l := prepared.Request.Limits
	budget := Budget{MaxSteps: l.MaxStepsPerRole, MaxOutputTokens: l.MaxOutputTokensPerCall, MaxDurationSeconds: l.MaxDurationSeconds}
	profile := &ProductionDomainProfileV1{SchemaVersion: 1, Kind: CollaborationProfile, InvocationID: in.CommandID}
	spec := ProductionSpec{DomainProfile: profile, Goal: prepared.Request.Goal, MaxConcurrent: l.MaxConcurrent, Budget: budget, Tasks: []ProductionTaskSpec{}}
	for index, role := range CollaborationRoles() {
		deps := []string{}
		if index > 0 {
			deps = []string{CollaborationRoles()[index-1].ID}
		}
		if role.ID == "reviewer" {
			deps = []string{"researcher", "analyst"}
		}
		spec.Tasks = append(spec.Tasks, ProductionTaskSpec{LocalID: role.ID, RoleID: role.ID, RoleRevision: 1, Recipe: "provider.text", TargetObjectID: prepared.Source.ObjectID, Goal: prepared.Request.Goal, DependsOn: deps, RequiresReview: true, Budget: budget})
	}
	out = ProductionPlan{ID: in.CommandID, RunID: uuid.NewString(), Revision: 1, Scope: prepared.Scope, Spec: spec, DomainProfile: profile, State: Queued}
	parent := Run{ID: out.RunID, SessionID: uuid.NewString(), Scope: out.Scope, Goal: spec.Goal, Modality: "coordination", Mode: "delegated", State: Queued, Revision: 1, PlanRevision: 1, Budget: budget}
	if e = insertProductionRun(ctx, tx, parent); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO production_plans(id,run_id,workspace_id,project_id,branch_id,actor_id,spec) VALUES($1,$2,$3,$4,$5,$6,$7)`, out.ID, out.RunID, out.Scope.WorkspaceID, out.Scope.ProjectID, out.Scope.BranchID, out.Scope.ActorID, marshal(spec)); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO production_plan_revisions(plan_id,revision,spec,actor_id,reason) VALUES($1,1,$2,$3,'explicit frozen sandbox collaboration approval')`, out.ID, marshal(spec), scope.ActorID); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO collaboration_plans(plan_id,prepare_id,admitted) VALUES($1,$2,$3)`, out.ID, in.PrepareCommandID, marshal(in)); e != nil {
		return out, e
	}
	for _, s := range spec.Tasks {
		task := ProductionTask{ID: uuid.NewString(), PlanID: out.ID, Revision: 1, Generation: 1, RunID: uuid.NewString(), State: "queued", Spec: s, Frozen: prepared.Source}
		c := CollaborationContext{PlanID: out.ID, TaskID: task.ID, RunID: task.RunID, Generation: 1, RoleID: s.RoleID, Prepared: prepared, Dependencies: []CollaborationDependency{}}
		c.InputDigest = collaborationContextDigest(c)
		if e = insertProductionRun(ctx, tx, collaborationTaskRun(out, task, c)); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO production_tasks(id,plan_id,local_id,run_id,spec,frozen) VALUES($1,$2,$3,$4,$5,$6)`, task.ID, out.ID, s.LocalID, task.RunID, marshal(s), marshal(task.Frozen)); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO production_task_runs(task_id,generation,run_id,plan_revision,spec,frozen) VALUES($1,1,$2,1,$3,$4)`, task.ID, task.RunID, marshal(s), marshal(task.Frozen)); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO collaboration_contexts(run_id,plan_id,task_id,generation,input_digest,context) VALUES($1,$2,$3,1,$4,$5)`, task.RunID, out.ID, task.ID, c.InputDigest, marshal(c)); e != nil {
			return out, e
		}
	}
	if _, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind) VALUES($1,$2,'start')`, out.ID, "orafo-plan-"+out.ID); e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	return r.Production(ctx, out.ID)
}
func collaborationContextTx(ctx context.Context, q branchQuery, runID string) (CollaborationContext, error) {
	var c CollaborationContext
	var raw []byte
	e := q.QueryRow(ctx, `SELECT context FROM collaboration_contexts WHERE run_id=$1`, runID).Scan(&raw)
	if e == nil {
		e = json.Unmarshal(raw, &c)
	}
	if e == nil && c.InputDigest != collaborationContextDigest(c) {
		e = collaborationError("COLLABORATION_CONTEXT_INVALID", "固定上下文摘要无法核对")
	}
	return c, e
}
func (r *Repository) CollaborationContext(ctx context.Context, run Run) (CollaborationContext, error) {
	c, e := collaborationContextTx(ctx, r.Pool, run.ID)
	if e == nil && (!isCollaborationRun(run) || c.InputDigest != run.ProductionDomain.SourceDigest || c.TaskID != run.ProductionTaskID || c.Generation != run.ProductionGeneration || !collaborationSameScope(c.Prepared.Scope, run.Scope)) {
		e = collaborationError("COLLABORATION_CONTEXT_INVALID", "运行不能替换岗位、范围或固定输入")
	}
	return c, e
}
func (r *Repository) checkCollaborationRunTx(ctx context.Context, tx pgx.Tx, run Run) error {
	if !isCollaborationRun(run) {
		return collaborationError("COLLABORATION_BINDING_INVALID", "缺少协作归属")
	}
	p, e := lockProduction(ctx, tx, run.ProductionDomain.InvocationID)
	if e != nil {
		return e
	}
	if p.DomainProfile == nil || p.DomainProfile.Kind != CollaborationProfile || p.Control != "" || p.State == Cancelled || p.State == Failed || !collaborationSameScope(p.Scope, run.Scope) {
		return collaborationError("COLLABORATION_CONTROL_PENDING", "父计划已停止或范围不一致")
	}
	task, e := scanProductionTask(tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE id=$1 AND plan_id=$2`, run.ProductionTaskID, p.ID))
	if e != nil {
		return e
	}
	if task.Control != "" || task.RunID != run.ID || task.Generation != run.ProductionGeneration || task.State != "running" {
		return collaborationError("COLLABORATION_CONTROL_PENDING", "任务已暂停、失效或代次变化")
	}
	c, e := collaborationContextTx(ctx, tx, run.ID)
	if e != nil {
		return e
	}
	if c.InputDigest != run.ProductionDomain.SourceDigest || c.Generation != task.Generation || c.RoleID != task.Spec.RoleID || !reflect.DeepEqual(run.Scope.AllowedTools, collaborationRoleTools(c.RoleID, c.Prepared.Request.CheckpointID != "")) {
		return collaborationError("COLLABORATION_BINDING_INVALID", "原运行工具、岗位或上下文绑定不一致")
	}
	if run.Scope.AllowGeneration || run.Modality != "text" || run.Mode != "discuss" || run.ContextPolicy != nil || run.Method != nil || run.SkillRef != "" || run.CanvasAgent != nil || run.PersonalAgent != nil || run.Brief != nil || len(run.ReferenceInputs) > 0 {
		return collaborationError("COLLABORATION_BINDING_INVALID", "协作岗位不能混入其他授权")
	}
	if time.Now().After(p.CreatedAt.Add(time.Duration(c.Prepared.Request.Limits.MaxDurationSeconds) * time.Second)) {
		return collaborationError("COLLABORATION_DEADLINE_REACHED", "已达原协作时限")
	}
	if e = r.checkCollaborationSourceTx(ctx, tx, c.Prepared); e != nil {
		return e
	}
	for _, dep := range c.Dependencies {
		var generation int
		var state, digest string
		e = tx.QueryRow(ctx, `SELECT t.generation,t.state,a.report->>'resultSHA256' FROM production_tasks t JOIN production_artifacts a ON a.task_id=t.id AND a.generation=t.generation WHERE t.id=$1 AND t.plan_id=$2 AND a.id=$3`, dep.TaskID, p.ID, dep.ArtifactID).Scan(&generation, &state, &digest)
		if e != nil || generation != dep.Generation || state != "delivered" || digest != dep.SHA256 {
			return collaborationError("COLLABORATION_DEPENDENCY_CONFLICT", "依赖候选已失效，不能发布旧上下文成果")
		}
	}
	return nil
}
func (r *Repository) checkCollaborationRun(ctx context.Context, run Run) error {
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	return r.checkCollaborationRunTx(ctx, tx, run)
}
func (r *Repository) reserveCollaborationAttemptTx(ctx context.Context, tx pgx.Tx, run Run, a Attempt) error {
	if e := r.checkCollaborationRunTx(ctx, tx, run); e != nil {
		return e
	}
	c, e := collaborationContextTx(ctx, tx, run.ID)
	if e != nil {
		return e
	}
	l := c.Prepared.Request.Limits
	if a.MethodConfigurationID != c.Prepared.ConfigurationID || a.Step < 1 || a.Step > l.MaxStepsPerRole || a.OperationID != fmt.Sprintf("%s-step-%04d", run.ID, a.Step) || a.Request.OperationID != a.OperationID || a.Request.Modality != "text" || a.Request.Count != 1 || a.Request.MaxOutputTokens != l.MaxOutputTokensPerCall || a.Request.Speech != nil || a.Request.Video != nil || a.Request.ImageEdit != nil || a.Request.Reference != nil || a.Request.ImageReferences != nil {
		return collaborationError("COLLABORATION_ATTEMPT_INVALID", "实际调用不符合原配置和预算")
	}
	if !reflect.DeepEqual(a.Request.Tools, collaborationSchemas(run.Scope)) {
		return collaborationError("COLLABORATION_ATTEMPT_INVALID", "实际工具白名单不一致")
	}
	input := 0
	for _, m := range a.Request.Messages {
		input += len([]rune(m.Content)) * 2
		if len(m.Images) > 0 {
			return collaborationError("COLLABORATION_ATTEMPT_INVALID", "不允许附加图像输入")
		}
	}
	if len(marshal(a.Request.Messages))+len(marshal(a.Request.Tools)) > l.MaxContextBytes || input > c.Prepared.Quote.InputTokensPerCall {
		return collaborationError("COLLABORATION_CONTEXT_OVERFLOW", "完整上下文超过批准范围，未截断派发")
	}
	quote, e := pricelist.QuoteCall(pricelist.Call{Modality: "text", Model: c.Prepared.Model, InputTokens: input, OutputTokens: a.Request.MaxOutputTokens})
	if e != nil {
		return e
	}
	var exists bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM collaboration_call_reservations WHERE operation_id=$1 AND plan_id=$2 AND run_id=$3)`, a.OperationID, c.PlanID, run.ID).Scan(&exists); e != nil {
		return e
	}
	if exists {
		return nil
	}
	tag, e := tx.Exec(ctx, `UPDATE collaboration_plans SET used_calls=used_calls+1,reserved_tokens=reserved_tokens+$2,reserved_credits=reserved_credits+$3 WHERE plan_id=$1 AND used_calls<$4 AND reserved_tokens+$2<=$5 AND reserved_credits+$3<=$6`, c.PlanID, input+a.Request.MaxOutputTokens, quote.Credits, l.MaxModelCalls, l.MaxTotalTokens, c.Prepared.Quote.MaxCredits)
	if e != nil {
		return e
	}
	if tag.RowsAffected() != 1 {
		return collaborationError("COLLABORATION_BUDGET_BLOCKED", "模型调用、总tokens或已批准费用上限不足；原回执保留")
	}
	_, e = tx.Exec(ctx, `INSERT INTO collaboration_call_reservations(operation_id,plan_id,run_id,input_tokens,output_tokens,credits,request_sha256,render_sha256) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, a.OperationID, c.PlanID, run.ID, input, a.Request.MaxOutputTokens, quote.Credits, collaborationHash(a.Request), a.Render.Hash)
	return e
}
