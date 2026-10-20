package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"reflect"
)

type ResearchMethodCandidateV1 struct {
	SchemaVersion  int                             `json:"schemaVersion"`
	Scope          SkillInvocationScopeV1          `json:"scope"`
	InvocationID   string                          `json:"invocationId"`
	RunID          string                          `json:"runId"`
	OperationID    string                          `json:"operationId"`
	MaterialDigest string                          `json:"materialDigest"`
	ToolCallSHA256 string                          `json:"toolCallSHA256"`
	Proposal       domain.ResearchMethodProposalV1 `json:"proposal"`
	Digest         string                          `json:"digest"`
}

func (r *Repository) saveResearchMethodCandidate(ctx context.Context, run Run, attempt Attempt, call gateway.ToolCall) (ResearchMethodCandidateV1, error) {
	var out ResearchMethodCandidateV1
	if e := validateResearchMethodModelRun(run); e != nil {
		return out, e
	}
	if e := validateResearchMethodModelRequest(run, attempt); e != nil {
		return out, e
	}
	if call.Function.Name != researchMethodTool || len(call.Function.Arguments) > 2*domain.ScriptFileMaxBytes {
		return out, invocationError("RESEARCH_PROPOSAL_INVALID", "原提案工具或完整输出大小无效；未截断")
	}
	var proposal domain.ResearchMethodProposalV1
	if e := json.Unmarshal([]byte(call.Function.Arguments), &proposal); e != nil {
		return out, invocationError("RESEARCH_PROPOSAL_INVALID", "模型提案不符合严格阶段合同；原输出保留")
	}
	if e := proposal.Validate(run.ResearchMethodModel.Plan, run.ResearchMethodModel.Working, run.ResearchMethodModel.Material.Request); e != nil {
		return out, runtimeDomainError(e)
	}
	d := run.ProductionDomain
	out = ResearchMethodCandidateV1{SchemaVersion: 1, Scope: invocationIdentity(run.Scope), InvocationID: d.InvocationID, RunID: run.ID, OperationID: attempt.OperationID, MaterialDigest: run.ResearchMethodModel.Material.Digest, ToolCallSHA256: imageHash(marshal(call)), Proposal: proposal}
	out.Digest = textRevisionHash(out)
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	// Original parent before project/member, then its original Run/Attempt. This
	// only retains a returned proposal; it grants no new dispatch or review.
	p, e := lockProduction(ctx, tx, d.InvocationID)
	if e != nil {
		return out, e
	}
	if p.DomainProfile == nil || p.DomainProfile.Kind != domain.ResearchMethodProfileV1 || invocationIdentity(p.Scope) != out.Scope {
		return out, invocationError("RESEARCH_MODEL_UNVERIFIABLE", "原候选父计划范围不同")
	}
	if e = projectAuthoringAuthority(ctx, tx, run.Scope); e != nil {
		return out, e
	}
	if e = validateBranch(ctx, tx, run.Scope, false); e != nil {
		return out, e
	}
	var frozen, old, request, render []byte
	if e = tx.QueryRow(ctx, `SELECT frozen,candidate FROM research_method_generations WHERE invocation_id=$1 AND operation_id=$2 AND run_id=$3 AND item_id=$4 AND generation=$5`, d.InvocationID, d.OperationID, run.ID, d.ItemID, d.Generation).Scan(&frozen, &old); e != nil {
		return out, e
	}
	var actual ResearchMethodModelSelectionV1
	if e = json.Unmarshal(frozen, &actual); e != nil {
		return out, e
	}
	if !reflect.DeepEqual(actual, *run.ResearchMethodModel) {
		return out, invocationError("RESEARCH_MODEL_UNVERIFIABLE", "原候选输入不一致")
	}
	if e = tx.QueryRow(ctx, `SELECT request,render FROM runtime_attempts WHERE operation_id=$1 AND run_id=$2 AND step=1`, attempt.OperationID, run.ID).Scan(&request, &render); e != nil {
		return out, e
	}
	var req gateway.Request
	var rendered PromptRender
	if json.Unmarshal(request, &req) != nil || json.Unmarshal(render, &rendered) != nil || string(marshal(req)) != string(marshal(attempt.Request)) || string(marshal(rendered)) != string(marshal(attempt.Render)) {
		return out, invocationError("RESEARCH_MODEL_UNVERIFIABLE", "候选没有对应实际原请求")
	}
	if len(old) > 0 {
		var existing ResearchMethodCandidateV1
		if e = json.Unmarshal(old, &existing); e != nil {
			return out, e
		}
		if !reflect.DeepEqual(existing, out) {
			return out, invocationError("RESEARCH_MODEL_UNVERIFIABLE", "原模型输出不能替换已存候选")
		}
		return existing, nil
	}
	if _, e = tx.Exec(ctx, `UPDATE research_method_generations SET candidate=$2 WHERE operation_id=$1`, d.OperationID, marshal(out)); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (a *Activities) finalizeResearchMethodModel(ctx context.Context, run Run, attempt Attempt) (StepResult, error) {
	attempt.Result.ToolMessages = nil
	fail := func(code, message string) {
		attempt.Status = "failed"
		attempt.Result.Outcome = "confirmed_failed"
		attempt.Error = &gateway.Error{Code: code, Message: message, Certainty: "confirmed_failed"}
	}
	if len(attempt.Result.ToolCalls) != 1 {
		fail("RESEARCH_PROPOSAL_TOOL_REQUIRED", "需要唯一完整的资料写作提案；原输出保留，未自动通过核对")
	} else {
		call := attempt.Result.ToolCalls[0]
		candidate, e := a.Repo.saveResearchMethodCandidate(ctx, run, attempt, call)
		if e != nil {
			var re *RuntimeError
			if !errors.As(runtimeDomainError(e), &re) {
				return StepResult{}, e
			}
			fail(re.Code, re.Message)
		} else {
			attempt.Status = "succeeded"
			attempt.Result.Outcome = "research_method_candidate"
			attempt.Result.Text = ""
			attempt.Result.ToolMessages = []gateway.Message{{Role: "tool", ToolCallID: call.ID, Content: string(marshal(domain.Row{"kind": "research-method-candidate", "runId": candidate.RunID, "digest": candidate.Digest, "humanReviewed": false}))}}
		}
	}
	attempt.Result.Artifacts = nil
	attempt.Result.ArtifactRefs = nil
	if e := a.Repo.Settle(ctx, attempt); e != nil {
		return StepResult{}, e
	}
	return attemptStep(attempt), nil
}
func researchMethodModelCompletionTx(ctx context.Context, tx pgx.Tx, run Run) error {
	if run.ResearchMethodModel == nil {
		return nil
	}
	if e := validateResearchMethodModelRun(run); e != nil {
		return e
	}
	var raw, result []byte
	var status string
	if e := tx.QueryRow(ctx, `SELECT g.candidate,a.status,a.result FROM research_method_generations g JOIN runtime_attempts a ON a.run_id=g.run_id AND a.operation_id=g.run_id||'-step-0001' WHERE g.run_id=$1`, run.ID).Scan(&raw, &status, &result); e != nil {
		return e
	}
	var candidate ResearchMethodCandidateV1
	var actual gateway.Result
	if json.Unmarshal(raw, &candidate) != nil || json.Unmarshal(result, &actual) != nil || status != "succeeded" || actual.Outcome != "research_method_candidate" || run.Result.Outcome != actual.Outcome || candidate.RunID != run.ID || candidate.OperationID != run.ID+"-step-0001" || candidate.MaterialDigest != run.ResearchMethodModel.Material.Digest {
		return invocationError("RESEARCH_MODEL_UNVERIFIABLE", "候选没有原已成功 Attempt 证明")
	}
	copy := candidate
	copy.Digest = ""
	if textRevisionHash(copy) != candidate.Digest {
		return invocationError("RESEARCH_MODEL_UNVERIFIABLE", "原候选完整性无法核对")
	}
	return nil
}
