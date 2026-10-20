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

func (r *Repository) saveInterviewMethodCandidate(ctx context.Context, run Run, attempt Attempt, call gateway.ToolCall) (InterviewMethodCandidateV1, error) {
	var out InterviewMethodCandidateV1
	if e := validateInterviewMethodRequest(run, attempt); e != nil {
		return out, e
	}
	if call.Function.Name != interviewMethodTool || len(call.Function.Arguments) > 131072 {
		return out, invocationError("INTERVIEW_PROPOSAL_INVALID", "需要唯一完整章节与逐句删改提案；原输出未截断")
	}
	var proposal domain.InterviewMethodProposalV1
	if e := json.Unmarshal([]byte(call.Function.Arguments), &proposal); e != nil {
		return out, invocationError("INTERVIEW_PROPOSAL_INVALID", "原提案不符合原转录逐句对应合同，原输出保留")
	}
	if e := domain.ValidateInterviewProposalSourceV1(run.InterviewMethodProgram.Request.Input, run.InterviewMethodProgram.Source, proposal); e != nil {
		return out, runtimeDomainError(e)
	}
	out = InterviewMethodCandidateV1{SchemaVersion: 1, RunID: run.ID, OperationID: attempt.OperationID, SourceDigest: run.InterviewMethodProgram.Source.Digest, ToolCallSHA256: imageHash(marshal(call)), Proposal: proposal}
	out.Digest = textRevisionHash(out)
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	p, e := lockProduction(ctx, tx, run.ProductionDomain.InvocationID)
	if e != nil {
		return out, e
	}
	if p.DomainProfile == nil || p.DomainProfile.Kind != domain.InterviewMethodProfileV1 || invocationIdentity(p.Scope) != invocationIdentity(run.Scope) {
		return out, invocationError("INTERVIEW_MODEL_UNVERIFIABLE", "原父计划范围不同")
	}
	// Returned results may be retained after pause/cancel. This grants no dispatch,
	// review, draft overwrite or document write; current read/write authority remains required.
	if e = projectAuthoringAuthority(ctx, tx, run.Scope); e != nil {
		return out, e
	}
	if e = validateBranch(ctx, tx, run.Scope, false); e != nil {
		return out, e
	}
	var frozen, old, request, render []byte
	if e = tx.QueryRow(ctx, `SELECT frozen,candidate FROM interview_method_invocations WHERE invocation_id=$1 AND run_id=$2`, p.ID, run.ID).Scan(&frozen, &old); e != nil {
		return out, e
	}
	var saved InterviewMethodSelectionV1
	if json.Unmarshal(frozen, &saved) != nil || !reflect.DeepEqual(saved, *run.InterviewMethodProgram) {
		return out, invocationError("INTERVIEW_MODEL_UNVERIFIABLE", "原候选固定输入不同")
	}
	if e = tx.QueryRow(ctx, `SELECT request,render FROM runtime_attempts WHERE operation_id=$1 AND run_id=$2 AND step=1`, attempt.OperationID, run.ID).Scan(&request, &render); e != nil {
		return out, e
	}
	var req gateway.Request
	var rr PromptRender
	if json.Unmarshal(request, &req) != nil || json.Unmarshal(render, &rr) != nil || string(marshal(req)) != string(marshal(attempt.Request)) || !reflect.DeepEqual(rr, attempt.Render) {
		return out, invocationError("INTERVIEW_MODEL_UNVERIFIABLE", "候选没有对应实际原 Attempt")
	}
	if len(old) > 0 {
		var existing InterviewMethodCandidateV1
		if json.Unmarshal(old, &existing) != nil || !reflect.DeepEqual(existing, out) {
			return out, invocationError("INTERVIEW_MODEL_UNVERIFIABLE", "原候选不能被不同结果替换")
		}
		return existing, nil
	}
	if _, e = tx.Exec(ctx, `UPDATE interview_method_invocations SET candidate=$2,revision=revision+1 WHERE invocation_id=$1`, p.ID, marshal(out)); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (a *Activities) finalizeInterviewMethod(ctx context.Context, run Run, attempt Attempt) (StepResult, error) {
	attempt.Result.ToolMessages = nil
	fail := func(code, msg string) {
		attempt.Status = "failed"
		attempt.Result.Outcome = "confirmed_failed"
		attempt.Error = &gateway.Error{Code: code, Message: msg, Certainty: "confirmed_failed"}
	}
	if len(attempt.Result.ToolCalls) != 1 {
		fail("INTERVIEW_PROPOSAL_TOOL_REQUIRED", "需要唯一节目语义工具提案；原输出保留，没有通过作者核对")
	} else {
		call := attempt.Result.ToolCalls[0]
		candidate, e := a.Repo.saveInterviewMethodCandidate(ctx, run, attempt, call)
		if e != nil {
			var re *RuntimeError
			if !errors.As(runtimeDomainError(e), &re) {
				return StepResult{}, e
			}
			fail(re.Code, re.Message)
		} else {
			attempt.Status = "succeeded"
			attempt.Result.Outcome = "interview_program_candidate"
			attempt.Result.Text = ""
			attempt.Result.ToolMessages = []gateway.Message{{Role: "tool", ToolCallID: call.ID, Content: string(marshal(domain.Row{"kind": "interview-program-candidate", "digest": candidate.Digest, "humanReviewed": false, "programAudio": "pending"}))}}
		}
	}
	attempt.Result.Artifacts = nil
	attempt.Result.ArtifactRefs = nil
	if e := a.Repo.Settle(ctx, attempt); e != nil {
		return StepResult{}, e
	}
	return attemptStep(attempt), nil
}
func interviewMethodCompletionTx(ctx context.Context, tx pgx.Tx, run Run) error {
	if run.InterviewMethodProgram == nil {
		return nil
	}
	if e := validateInterviewMethodRun(run); e != nil {
		return e
	}
	var raw, result []byte
	var status string
	if e := tx.QueryRow(ctx, `SELECT i.candidate,a.status,a.result FROM interview_method_invocations i JOIN runtime_attempts a ON a.run_id=i.run_id AND a.operation_id=i.run_id||'-step-0001' WHERE i.run_id=$1`, run.ID).Scan(&raw, &status, &result); e != nil {
		return e
	}
	var c InterviewMethodCandidateV1
	var rr gateway.Result
	if json.Unmarshal(raw, &c) != nil || json.Unmarshal(result, &rr) != nil || status != "succeeded" || rr.Outcome != "interview_program_candidate" || run.Result.Outcome != rr.Outcome || c.RunID != run.ID || c.OperationID != run.ID+"-step-0001" || c.SourceDigest != run.InterviewMethodProgram.Source.Digest || domain.ValidateInterviewProposalSourceV1(run.InterviewMethodProgram.Request.Input, run.InterviewMethodProgram.Source, c.Proposal) != nil {
		return invocationError("INTERVIEW_MODEL_UNVERIFIABLE", "节目语义候选没有原成功 Attempt 证明")
	}
	var original domain.InterviewMethodProposalV1
	if len(rr.ToolCalls) != 1 || rr.ToolCalls[0].Function.Name != interviewMethodTool || imageHash(marshal(rr.ToolCalls[0])) != c.ToolCallSHA256 || json.Unmarshal([]byte(rr.ToolCalls[0].Function.Arguments), &original) != nil || !reflect.DeepEqual(original, c.Proposal) {
		return invocationError("INTERVIEW_MODEL_UNVERIFIABLE", "候选与原实际模型工具响应不同")
	}
	copy := c
	copy.Digest = ""
	if textRevisionHash(copy) != c.Digest {
		return invocationError("INTERVIEW_MODEL_UNVERIFIABLE", "原候选摘要不同")
	}
	return nil
}
