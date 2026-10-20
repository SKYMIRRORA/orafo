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

func (r *Repository) saveLongVideoMethodCandidate(ctx context.Context, run Run, attempt Attempt, call gateway.ToolCall) (LongVideoMethodCandidateV1, error) {
	var out LongVideoMethodCandidateV1
	if e := validateLongVideoMethodRequest(run, attempt); e != nil {
		return out, e
	}
	if call.Function.Name != longVideoMethodTool || len(call.Function.Arguments) > 131072 {
		return out, invocationError("LONG_VIDEO_PROPOSAL_INVALID", "需要唯一完整短片提案；原输出未截断")
	}
	var proposal domain.LongVideoMethodProposalV1
	if e := json.Unmarshal([]byte(call.Function.Arguments), &proposal); e != nil {
		return out, invocationError("LONG_VIDEO_PROPOSAL_INVALID", "原提案不符合严格短片结构合同，原输出保留")
	}
	if e := domain.ValidateLongVideoMethodDraftV1(run.LongVideoMethodStructure.Request.Input, run.LongVideoMethodStructure.Source, proposal); e != nil {
		return out, runtimeDomainError(e)
	}
	out = LongVideoMethodCandidateV1{SchemaVersion: 1, RunID: run.ID, OperationID: attempt.OperationID, SourceDigest: run.LongVideoMethodStructure.Source.Digest, ToolCallSHA256: imageHash(marshal(call)), Proposal: proposal}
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
	if p.DomainProfile == nil || p.DomainProfile.Kind != domain.LongVideoMethodProfileV1 || invocationIdentity(p.Scope) != invocationIdentity(run.Scope) {
		return out, invocationError("LONG_VIDEO_MODEL_UNVERIFIABLE", "原父计划范围不同")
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
	if e = tx.QueryRow(ctx, `SELECT frozen,candidate FROM long_video_method_invocations WHERE invocation_id=$1 AND run_id=$2`, p.ID, run.ID).Scan(&frozen, &old); e != nil {
		return out, e
	}
	var saved LongVideoMethodSelectionV1
	if json.Unmarshal(frozen, &saved) != nil || !reflect.DeepEqual(saved, *run.LongVideoMethodStructure) {
		return out, invocationError("LONG_VIDEO_MODEL_UNVERIFIABLE", "原候选固定输入不同")
	}
	if e = tx.QueryRow(ctx, `SELECT request,render FROM runtime_attempts WHERE operation_id=$1 AND run_id=$2 AND step=1`, attempt.OperationID, run.ID).Scan(&request, &render); e != nil {
		return out, e
	}
	var req gateway.Request
	var rr PromptRender
	if json.Unmarshal(request, &req) != nil || json.Unmarshal(render, &rr) != nil || string(marshal(req)) != string(marshal(attempt.Request)) || !reflect.DeepEqual(rr, attempt.Render) {
		return out, invocationError("LONG_VIDEO_MODEL_UNVERIFIABLE", "候选没有对应实际原 Attempt")
	}
	if len(old) > 0 {
		var existing LongVideoMethodCandidateV1
		if json.Unmarshal(old, &existing) != nil || !reflect.DeepEqual(existing, out) {
			return out, invocationError("LONG_VIDEO_MODEL_UNVERIFIABLE", "原候选不能被不同结果替换")
		}
		return existing, nil
	}
	if _, e = tx.Exec(ctx, `UPDATE long_video_method_invocations SET candidate=$2,revision=revision+1 WHERE invocation_id=$1`, p.ID, marshal(out)); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (a *Activities) finalizeLongVideoMethod(ctx context.Context, run Run, attempt Attempt) (StepResult, error) {
	attempt.Result.ToolMessages = nil
	fail := func(code, msg string) {
		attempt.Status = "failed"
		attempt.Result.Outcome = "confirmed_failed"
		attempt.Error = &gateway.Error{Code: code, Message: msg, Certainty: "confirmed_failed"}
	}
	if len(attempt.Result.ToolCalls) != 1 {
		fail("LONG_VIDEO_PROPOSAL_TOOL_REQUIRED", "需要唯一短片结构工具提案；原输出保留，没有通过作者核对")
	} else {
		call := attempt.Result.ToolCalls[0]
		candidate, e := a.Repo.saveLongVideoMethodCandidate(ctx, run, attempt, call)
		if e != nil {
			var re *RuntimeError
			if !errors.As(runtimeDomainError(e), &re) {
				return StepResult{}, e
			}
			fail(re.Code, re.Message)
		} else {
			attempt.Status = "succeeded"
			attempt.Result.Outcome = "long_video_recut_candidate"
			attempt.Result.Text = ""
			attempt.Result.ToolMessages = []gateway.Message{{Role: "tool", ToolCallID: call.ID, Content: string(marshal(domain.Row{"kind": "long-video-recut-candidate", "digest": candidate.Digest, "humanReviewed": false, "drawings": "pending"}))}}
		}
	}
	attempt.Result.Artifacts = nil
	attempt.Result.ArtifactRefs = nil
	if e := a.Repo.Settle(ctx, attempt); e != nil {
		return StepResult{}, e
	}
	return attemptStep(attempt), nil
}
func longVideoMethodCompletionTx(ctx context.Context, tx pgx.Tx, run Run) error {
	if run.LongVideoMethodStructure == nil {
		return nil
	}
	if e := validateLongVideoMethodRun(run); e != nil {
		return e
	}
	var raw, result []byte
	var status string
	if e := tx.QueryRow(ctx, `SELECT i.candidate,a.status,a.result FROM long_video_method_invocations i JOIN runtime_attempts a ON a.run_id=i.run_id AND a.operation_id=i.run_id||'-step-0001' WHERE i.run_id=$1`, run.ID).Scan(&raw, &status, &result); e != nil {
		return e
	}
	var c LongVideoMethodCandidateV1
	var rr gateway.Result
	if json.Unmarshal(raw, &c) != nil || json.Unmarshal(result, &rr) != nil || status != "succeeded" || rr.Outcome != "long_video_recut_candidate" || run.Result.Outcome != rr.Outcome || c.RunID != run.ID || c.OperationID != run.ID+"-step-0001" || c.SourceDigest != run.LongVideoMethodStructure.Source.Digest || domain.ValidateLongVideoMethodDraftV1(run.LongVideoMethodStructure.Request.Input, run.LongVideoMethodStructure.Source, c.Proposal) != nil {
		return invocationError("LONG_VIDEO_MODEL_UNVERIFIABLE", "短片候选没有原成功 Attempt 证明")
	}
	var original domain.LongVideoMethodProposalV1
	if len(rr.ToolCalls) != 1 || rr.ToolCalls[0].Function.Name != longVideoMethodTool || imageHash(marshal(rr.ToolCalls[0])) != c.ToolCallSHA256 || json.Unmarshal([]byte(rr.ToolCalls[0].Function.Arguments), &original) != nil || !reflect.DeepEqual(original, c.Proposal) {
		return invocationError("LONG_VIDEO_MODEL_UNVERIFIABLE", "候选与原实际模型工具响应不同")
	}
	copy := c
	copy.Digest = ""
	if textRevisionHash(copy) != c.Digest {
		return invocationError("LONG_VIDEO_MODEL_UNVERIFIABLE", "原候选摘要不同")
	}
	return nil
}
