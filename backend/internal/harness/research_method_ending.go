package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
)

// Internal settlement authority comes only from an applied original end
// receipt, never from a caller kind/string or a stale user's read permission.
func researchEndAuthorityTx(ctx context.Context, tx pgx.Tx, p ProductionPlan) error {
	if p.DomainProfile == nil || p.DomainProfile.Kind != domain.ResearchMethodProfileV1 || p.DomainProfile.InvocationID != p.ID || p.Control != "cancel" {
		return invocationError("RESEARCH_END_PROOF_INVALID", "原结束范围无法核对")
	}
	var lifecycle string
	if e := tx.QueryRow(ctx, `SELECT lifecycle FROM research_method_invocations WHERE invocation_id=$1`, p.ID).Scan(&lifecycle); e != nil {
		return e
	}
	if lifecycle != "ending" && lifecycle != "ended" {
		return invocationError("RESEARCH_END_PROOF_INVALID", "原制作没有实际结束请求")
	}
	proof, e := scanResearchControl(tx.QueryRow(ctx, `SELECT `+researchModelReceiptColumns+` FROM research_method_actions a JOIN production_plans p ON p.id=a.invocation_id WHERE a.invocation_id=$1 AND a.kind='control.end' AND a.state='applied'`, p.ID))
	if e != nil {
		return e
	}
	if proof.Scope != invocationIdentity(p.Scope) || proof.InvocationID != p.ID || proof.Control != "cancel" || proof.Request == nil || proof.Request.Kind != "end" {
		return invocationError("RESEARCH_END_PROOF_INVALID", "原作者结束回执无法完整核对")
	}
	return nil
}
func researchSettlementRecordTx(ctx context.Context, tx pgx.Tx, p ProductionPlan) (data.ResearchMethodRecordV1, error) {
	var out data.ResearchMethodRecordV1
	var lifecycle string
	if e := tx.QueryRow(ctx, `SELECT lifecycle FROM research_method_invocations WHERE invocation_id=$1`, p.ID).Scan(&lifecycle); e != nil {
		return out, e
	}
	if lifecycle != "ending" && lifecycle != "ended" {
		return data.ResearchMethodRecordTx(ctx, tx, data.Principal{WorkspaceID: p.Scope.WorkspaceID, UserID: p.Scope.ActorID}, p.Scope.ProjectID, p.Scope.BranchID, p.ID, false)
	}
	if e := researchEndAuthorityTx(ctx, tx, p); e != nil {
		return out, e
	}
	var initial, used []byte
	if e := tx.QueryRow(ctx, `SELECT invocation_id,revision,stage,lifecycle,initial_plan,used_budget FROM research_method_invocations WHERE invocation_id=$1`, p.ID).Scan(&out.InvocationID, &out.Revision, &out.Stage, &out.Lifecycle, &initial, &used); e != nil {
		return out, e
	}
	if e := json.Unmarshal(initial, &out.InitialPlan); e != nil {
		return out, e
	}
	if e := json.Unmarshal(used, &out.UsedBudget); e != nil {
		return out, e
	}
	if e := out.InitialPlan.Input.Budget.Validate(); e != nil {
		return out, e
	}
	if e := out.UsedBudget.Validate(out.InitialPlan.Input.Budget); e != nil {
		return out, e
	}
	var ledger domain.ResearchMethodBudgetUsageV1
	if e := tx.QueryRow(ctx, `SELECT COALESCE(sum((allocation->>'providerOperations')::int),0),COALESCE(sum((allocation->>'reservedOutputTokens')::int),0),COALESCE(sum((allocation->>'localOperations')::int),0),COALESCE(sum((allocation->>'redo')::int),0) FROM research_method_budget_allocations WHERE invocation_id=$1`, p.ID).Scan(&ledger.ProviderOperations, &ledger.ReservedOutputTokens, &ledger.LocalOperations, &ledger.Redo); e != nil {
		return out, e
	}
	if ledger != out.UsedBudget {
		return out, invocationError("RESEARCH_BUDGET_UNVERIFIABLE", "原结束预算账本不一致")
	}
	return out, nil
}

// A late original provider result may be settled after a previously authorized
// end and later revocation. No candidate/Script/asset/review is created here.
func (a *Activities) finalizeResearchMethodEndedResult(ctx context.Context, run Run, attempt Attempt) (StepResult, error) {
	if e := validateResearchMethodModelRequest(run, attempt); e != nil {
		return StepResult{}, e
	}
	tx, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		return StepResult{}, e
	}
	defer tx.Rollback(ctx)
	p, e := lockProduction(ctx, tx, run.ProductionDomain.InvocationID)
	if e != nil {
		return StepResult{}, e
	}
	if e = researchEndAuthorityTx(ctx, tx, p); e != nil {
		return StepResult{}, e
	}
	var allowed bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM research_method_generations g JOIN runtime_attempts a ON a.run_id=g.run_id WHERE g.invocation_id=$1 AND g.run_id=$2 AND g.frozen=$3::jsonb AND a.operation_id=$4 AND a.request=$5::jsonb AND a.render=$6::jsonb)`, p.ID, run.ID, marshal(run.ResearchMethodModel), attempt.OperationID, marshal(attempt.Request), marshal(attempt.Render)).Scan(&allowed); e != nil {
		return StepResult{}, e
	}
	if !allowed {
		return StepResult{}, invocationError("RESEARCH_END_PROOF_INVALID", "晚到结果不是原已发请求")
	}
	if e = tx.Commit(ctx); e != nil {
		return StepResult{}, e
	}
	attempt.Status = "succeeded"
	attempt.Result.Outcome = "research_method_stopped_result"
	attempt.Result.Artifacts = nil
	attempt.Result.ArtifactRefs = nil
	attempt.Result.ToolMessages = nil
	if e = a.Repo.Settle(ctx, attempt); e != nil {
		return StepResult{}, e
	}
	return StepResult{Outcome: "controlled", Reason: "原制作已结束；晚到原响应已保留，未新建候选或作品", Result: publicProviderResult(attempt.Result), Step: attempt.Step}, nil
}

func (r *Repository) researchMethodIsEnding(ctx context.Context, run Run) (bool, error) {
	if run.ResearchMethodModel == nil {
		return false, nil
	}
	if e := validateResearchMethodModelRun(run); e != nil {
		return false, e
	}
	var lifecycle string
	e := r.Pool.QueryRow(ctx, `SELECT i.lifecycle FROM research_method_invocations i JOIN production_plans p ON p.id=i.invocation_id WHERE i.invocation_id=$1 AND p.workspace_id=$2 AND p.project_id=$3 AND p.branch_id=$4 AND p.actor_id=$5`, run.ProductionDomain.InvocationID, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ActorID).Scan(&lifecycle)
	return lifecycle == "ending" || lifecycle == "ended", e
}
func (a *Activities) recoverResearchMethodEndedResult(ctx context.Context, run Run, step int) (StepResult, bool, error) {
	ending, e := a.Repo.researchMethodIsEnding(ctx, run)
	if e != nil {
		return StepResult{}, false, e
	}
	if !ending || step != 1 {
		return StepResult{}, false, nil
	}
	attempt, e := a.Repo.Attempt(ctx, run.ID+"-step-0001")
	if e == pgx.ErrNoRows {
		return StepResult{}, false, nil
	}
	if e != nil {
		return StepResult{}, false, e
	}
	if attempt.Status == "succeeded" || attempt.Status == "failed" {
		return attemptStep(attempt), true, nil
	}
	deleted, e := a.Repo.PayloadDeleted(ctx, attempt.OperationID)
	if e != nil {
		return StepResult{}, false, e
	}
	if deleted {
		return StepResult{Step: step, Outcome: "requires_input", Reason: "SOURCE_DELETED: 原载荷已删除，不恢复结束前内容"}, true, nil
	}
	result, e := a.loadSpool(attempt.OperationID)
	if os.IsNotExist(e) {
		return StepResult{}, false, nil
	}
	if e != nil {
		return StepResult{}, false, e
	}
	attempt.Result = result
	out, e := a.finalizeResearchMethodEndedResult(ctx, run, attempt)
	return out, true, e
}
