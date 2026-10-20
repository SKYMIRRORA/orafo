package data

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type ResearchMethodRecordV1 struct {
	SchemaVersion   int                                  `json:"schemaVersion"`
	InvocationID    string                               `json:"invocationId"`
	Revision        int64                                `json:"revision"`
	RecordsRevision int64                                `json:"recordsRevision"`
	Stage           string                               `json:"stage"`
	State           string                               `json:"state"`
	Reason          string                               `json:"reason"`
	Lifecycle       string                               `json:"lifecycle"`
	InitialPlan     domain.ResearchMethodInitialPlanV1   `json:"initialPlan"`
	CurrentPlan     domain.ResearchMethodInitialPlanV1   `json:"currentPlan"`
	Sources         domain.ResearchMethodSourcePreviewV1 `json:"sources"`
	Working         domain.ResearchMethodWorkingStateV1  `json:"working"`
	WorkingDigest   string                               `json:"workingDigest"`
	UsedBudget      domain.ResearchMethodBudgetUsageV1   `json:"usedBudget"`
	CreatedAt       time.Time                            `json:"createdAt"`
	UpdatedAt       time.Time                            `json:"updatedAt"`
}

func researchMethodParentLock(ctx context.Context, tx pgx.Tx, id string) error {
	if !domain.ValidProjectRecipeID(id) {
		return domain.E("research_action_invalid", "原制作身份无效")
	}
	_, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "production:"+id)
	return e
}
func researchMethodParentScope(ctx context.Context, q querier, p Principal, project, branch, id string, write bool) error {
	if e := researchMethodSourceAccess(ctx, q, p, project, branch); e != nil {
		return e
	}
	if write {
		if _, e := collaborationAccess(ctx, q, p, project, true, false); e != nil {
			return e
		}
	}
	var ws, pr, br, actor string
	var raw []byte
	e := q.QueryRow(ctx, `SELECT workspace_id,project_id,branch_id,actor_id,spec FROM production_plans WHERE id=$1`, id).Scan(&ws, &pr, &br, &actor, &raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.E("not_found", "原资料写作计划尚不可读取")
	}
	if e != nil {
		return e
	}
	if ws != p.WorkspaceID || pr != project || br != branch || actor != p.UserID {
		return domain.E("not_found", "原资料写作不属于当前作者范围")
	}
	var spec struct {
		DomainProfile struct {
			SchemaVersion int    `json:"schemaVersion"`
			Kind          string `json:"kind"`
			InvocationID  string `json:"invocationId"`
		} `json:"domainProfile"`
	}
	if json.Unmarshal(raw, &spec) != nil || spec.DomainProfile.SchemaVersion != 1 || spec.DomainProfile.Kind != domain.ResearchMethodProfileV1 || spec.DomainProfile.InvocationID != id {
		return domain.E("research_record_unverifiable", "原 Production 没有对应资料写作合同")
	}
	return nil
}
func researchMethodProjectLock(ctx context.Context, tx pgx.Tx, p Principal, project, branch string) error {
	var ws string
	if e := tx.QueryRow(ctx, `SELECT workspace_id::text FROM projects WHERE id=$1 FOR UPDATE`, project).Scan(&ws); e != nil {
		return e
	}
	if ws != p.WorkspaceID {
		return domain.E("not_found", "项目不在当前工作区")
	}
	if _, e := collaborationAccess(ctx, tx, p, project, true, true); e != nil {
		return e
	}
	if _, e := branchRow(ctx, tx, project, branch); e != nil {
		return e
	}
	return CheckProjectProductionAllowedTx(ctx, tx, p.WorkspaceID, project)
}
func ResearchMethodRecordTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, id string, write bool) (ResearchMethodRecordV1, error) {
	var v ResearchMethodRecordV1
	v.SchemaVersion = 1
	if e := researchMethodParentScope(ctx, tx, p, project, branch, id, write); e != nil {
		return v, e
	}
	var initial, current, sources, working, used []byte
	e := tx.QueryRow(ctx, `SELECT invocation_id,revision,records_revision,stage,state,reason,lifecycle,initial_plan,current_plan,source_preview,working_state,working_digest,used_budget,created_at,updated_at FROM research_method_invocations WHERE invocation_id=$1`, id).Scan(&v.InvocationID, &v.Revision, &v.RecordsRevision, &v.Stage, &v.State, &v.Reason, &v.Lifecycle, &initial, &current, &sources, &working, &v.WorkingDigest, &used, &v.CreatedAt, &v.UpdatedAt)
	if errors.Is(e, pgx.ErrNoRows) {
		return v, domain.E("not_found", "原资料写作记录尚不可读取")
	}
	if e != nil {
		return v, e
	}
	for _, x := range []struct {
		raw  []byte
		into any
	}{{initial, &v.InitialPlan}, {current, &v.CurrentPlan}, {sources, &v.Sources}, {working, &v.Working}, {used, &v.UsedBudget}} {
		if e = json.Unmarshal(x.raw, x.into); e != nil {
			return ResearchMethodRecordV1{}, e
		}
	}
	for _, plan := range []domain.ResearchMethodInitialPlanV1{v.InitialPlan, v.CurrentPlan} {
		actual, e := domain.CompileResearchMethodInitialPlanV1(plan.Input, plan.Sources)
		if e != nil || !reflect.DeepEqual(actual, plan) {
			return ResearchMethodRecordV1{}, domain.E("research_record_unverifiable", "原完整资料或预算计划无法核对")
		}
	}
	// Only explicit source edits may change currentPlan; they can never enlarge
	// the admitted budget, deliverables, model limits or section capacity.
	initialInput, currentInput := v.InitialPlan.Input, v.CurrentPlan.Input
	initialInput.Sources = nil
	currentInput.Sources = nil
	initialInput.NoSources = false
	currentInput.NoSources = false
	if !reflect.DeepEqual(initialInput, currentInput) || !reflect.DeepEqual(v.Sources.Sources, v.CurrentPlan.Sources) || v.Sources.Scope != (domain.ResearchMethodScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, ActorID: p.UserID}) || v.Sources.NoSources != v.CurrentPlan.Input.NoSources {
		return ResearchMethodRecordV1{}, domain.E("research_record_unverifiable", "原范围、上限或资料谱系不能核对")
	}
	copySource := v.Sources
	copySource.Digest = ""
	if Hash(string(marshalJSON(copySource))) != v.Sources.Digest || domain.ResearchMethodWorkingStateDigestV1(v.Working) != v.WorkingDigest {
		return ResearchMethodRecordV1{}, domain.E("research_record_unverifiable", "原状态或资料校验不一致")
	}
	if e = v.Working.Validate(v.CurrentPlan); e != nil {
		return ResearchMethodRecordV1{}, e
	}
	if e = v.UsedBudget.Validate(v.InitialPlan.Input.Budget); e != nil {
		return ResearchMethodRecordV1{}, e
	}
	var ledger domain.ResearchMethodBudgetUsageV1
	if e = tx.QueryRow(ctx, `SELECT COALESCE(sum((allocation->>'providerOperations')::integer),0),COALESCE(sum((allocation->>'reservedOutputTokens')::integer),0),COALESCE(sum((allocation->>'localOperations')::integer),0),COALESCE(sum((allocation->>'redo')::integer),0) FROM research_method_budget_allocations WHERE invocation_id=$1`, id).Scan(&ledger.ProviderOperations, &ledger.ReservedOutputTokens, &ledger.LocalOperations, &ledger.Redo); e != nil {
		return ResearchMethodRecordV1{}, e
	}
	if ledger != v.UsedBudget {
		return ResearchMethodRecordV1{}, domain.E("research_budget_unverifiable", "原操作分配与实际预算账本不一致")
	}
	v.CreatedAt = v.CreatedAt.UTC()
	v.UpdatedAt = v.UpdatedAt.UTC()
	return v, nil
}

// Called by the concrete admission after its original Production parent is
// inserted in the same transaction. No workflow, child or provider is started.
func CreateResearchMethodStateTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, id string, plan domain.ResearchMethodInitialPlanV1, source domain.ResearchMethodSourcePreviewV1, definition domain.ResearchMethodExecutionV1, dependencyLock json.RawMessage) error {
	if e := researchMethodParentLock(ctx, tx, id); e != nil {
		return e
	}
	if e := researchMethodParentScope(ctx, tx, p, project, branch, id, true); e != nil {
		return e
	}
	if e := definition.Validate(); e != nil {
		return e
	}
	var lock struct {
		ID        string `json:"id"`
		InstallID string `json:"installId"`
	}
	if json.Unmarshal(dependencyLock, &lock) != nil || !domain.ValidProjectRecipeID(lock.ID) || !domain.ValidProjectRecipeID(lock.InstallID) {
		return domain.E("research_record_unverifiable", "固定方法依赖身份不完整")
	}
	actual, e := domain.CompileResearchMethodInitialPlanV1(plan.Input, source.Sources)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(actual, plan) || source.Scope != (domain.ResearchMethodScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, ActorID: p.UserID}) {
		return domain.E("research_source_changed", "本次实际资料与完整计划不一致")
	}
	resolved, e := ResolveResearchMethodSourcesTx(ctx, tx, p, project, domain.ResearchMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: branch, Sources: plan.Input.Sources, NoSources: plan.Input.NoSources})
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(resolved, source) {
		return domain.E("research_source_changed", "实际来源与入场时固定的完整资料证明不同")
	}
	working := domain.NewResearchMethodWorkingStateV1()
	digest := domain.ResearchMethodWorkingStateDigestV1(working)
	usage, e := domain.ReserveResearchMethodBudgetV1(plan.Input.Budget, domain.ResearchMethodBudgetUsageV1{}, 0, 0, 1, 0)
	if e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO research_method_invocations(invocation_id,admission_id,definition,dependency_lock,initial_plan,current_plan,source_preview,working_state,working_digest,used_budget) VALUES($1,$1,$2,$3,$4,$4,$5,$6,$7,$8)`, id, marshalJSON(definition), dependencyLock, marshalJSON(plan), marshalJSON(source), marshalJSON(working), digest, marshalJSON(usage)); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO research_method_revisions(invocation_id,revision,current_plan,source_preview,working_state,working_digest) VALUES($1,1,$2,$3,$4,$5)`, id, marshalJSON(plan), marshalJSON(source), marshalJSON(working), digest); e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO research_method_budget_allocations(operation_id,invocation_id,allocation) VALUES($1,$2,$3)`, domain.ResearchMethodDerivedID(id, "operation", "admission"), id, marshalJSON(domain.ResearchMethodBudgetUsageV1{LocalOperations: 1}))
	return e
}
func researchMethodReadyTx(ctx context.Context, tx pgx.Tx, p Principal, project string, a domain.ResearchMethodActionV1) (ResearchMethodRecordV1, error) {
	return researchMethodReadyExceptRunTx(ctx, tx, p, project, a, "")
}
func researchMethodReadyExceptRunTx(ctx context.Context, tx pgx.Tx, p Principal, project string, a domain.ResearchMethodActionV1, originalRun string) (ResearchMethodRecordV1, error) {
	r, e := ResearchMethodRecordTx(ctx, tx, p, project, a.BranchID, a.InvocationID, true)
	if e != nil {
		return r, e
	}
	if r.Revision != a.ExpectedRevision || r.CurrentPlan.SourcesDigest != a.SourcesDigest {
		return r, domain.E("research_action_changed", "原制作修订或资料已变化，请保留原请求核对")
	}
	var control string
	var enabled, within, pending bool
	e = tx.QueryRow(ctx, `SELECT p.control,EXISTS(SELECT 1 FROM runtime_skill_installs s WHERE s.id=i.dependency_lock->>'installId' AND s.workspace_id=$2 AND s.project_id=$3 AND s.status='enabled' AND s.dependency_lock_id=i.dependency_lock->>'id'),now()<i.created_at+make_interval(secs=>(i.initial_plan->'input'->'budget'->>'maxDurationSeconds')::integer),EXISTS(SELECT 1 FROM research_method_actions a WHERE a.invocation_id=i.invocation_id AND a.state='received' AND a.message_id<>$4) OR EXISTS(SELECT 1 FROM research_method_generations g WHERE g.invocation_id=i.invocation_id AND g.run_id<>$5 AND g.state NOT IN('succeeded','failed','cancelled')) FROM research_method_invocations i JOIN production_plans p ON p.id=i.invocation_id WHERE i.invocation_id=$1`, a.InvocationID, p.WorkspaceID, project, a.MessageID, originalRun).Scan(&control, &enabled, &within, &pending)
	if e != nil {
		return r, e
	}
	if r.Lifecycle != "active" || control != "" || !enabled || !within {
		return r, domain.E("research_action_stopped", "原制作已暂停、结束、超时或固定安装变化；未继续写入")
	}
	if pending {
		return r, domain.E("research_action_pending", "仍有原操作或模型结果未核对，不能覆盖当前制作")
	}
	current, e := ResolveResearchMethodSourcesTx(ctx, tx, p, project, domain.ResearchMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: a.BranchID, Sources: r.CurrentPlan.Input.Sources, NoSources: r.CurrentPlan.Input.NoSources})
	if e != nil {
		return r, e
	}
	if current.Digest != r.Sources.Digest {
		return r, domain.E("research_source_changed", "原资料权限、版本或允许范围已变化；没有静默换入新来源")
	}
	return r, nil
}
