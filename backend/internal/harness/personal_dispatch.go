package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"

	"orafo/internal/data"
	"orafo/internal/gateway"
)

// A missing provenance record is not permission to reconstruct an old request.
// In particular, direct memory/report replies must already have their original
// pins in the saved render. Ordinary profile edits do not revoke a request.
func validatePersonalDispatchMaterial(run Run, attempt Attempt) error {
	if run.PersonalAgent == nil {
		return nil
	}
	if attempt.RunID != run.ID || attempt.OperationID != fmt.Sprintf("%s-step-%04d", run.ID, attempt.Step) || attempt.Render.Compiler != "orafo-personal-agent-v1" || attempt.Render.Hash == "" || attempt.Render.PayloadDeleted || string(marshal(attempt.Request.Messages)) != string(marshal(attempt.Render.Messages)) {
		return personalError("PERSONAL_CONTEXT_UNPROVABLE", "原个人请求缺少可核对的上下文来源；已保留原身份，未发送新请求")
	}
	checked := attempt.Render
	RefreshRenderHash(&checked)
	if checked.Hash != attempt.Render.Hash {
		return personalError("PERSONAL_CONTEXT_UNPROVABLE", "原个人上下文摘要不一致；已保留原身份，未发送新请求")
	}
	if run.PersonalAgent.MemberPersonaID != "" {
		message, err := memberPrompt(run)
		if err != nil {
			return err
		}
		if len(attempt.Render.Messages) == 0 || !reflect.DeepEqual(attempt.Render.Messages[0], message) {
			return personalError("MEMBER_BINDING_INVALID", "原成员提示词与固定配置不一致，未发送请求")
		}
	}
	for id, revision := range attempt.Render.PersonalMemorySources {
		if !personalID(id) || revision < 1 {
			return personalError("PERSONAL_CONTEXT_UNPROVABLE", "原个人记忆来源身份或版本无效，未发送旧内容")
		}
	}
	for id, revision := range personalMemoryMessageSources(attempt.Request.Messages) {
		if revision < 1 || attempt.Render.PersonalMemorySources[id] != revision {
			return personalError("PERSONAL_CONTEXT_UNPROVABLE", "原记忆回执缺少来源版本，未重新构造或发送旧内容")
		}
	}
	_, inheritedReports := personalContextMessageSources(attempt.Request.Messages)
	for id, digest := range inheritedReports {
		if digest == "" || attempt.Render.PersonalSandboxReports[id] != digest {
			return personalError("PERSONAL_CONTEXT_UNPROVABLE", "原会话引用的检查报告缺少固定来源摘要，未发送旧报告")
		}
	}
	reports := map[string]bool{}
	for _, message := range attempt.Request.Messages {
		for _, call := range message.ToolCalls {
			if message.Role == "assistant" && call.Function.Name == "sandbox_report_read" {
				reports[call.ID] = true
			}
		}
		if message.Role != "tool" || !reports[message.ToolCallID] {
			continue
		}
		var reply struct {
			RunID    string          `json:"runId"`
			Ready    bool            `json:"ready"`
			Resource SandboxResource `json:"resource"`
		}
		if json.Unmarshal([]byte(message.Content), &reply) == nil && reply.Ready && (reply.Resource.SHA256 == "" || attempt.Render.PersonalSandboxReports[reply.RunID] != reply.Resource.SHA256) {
			return personalError("PERSONAL_CONTEXT_UNPROVABLE", "原检查回执缺少固定来源摘要，未发送旧报告")
		}
	}
	return nil
}

// checkPersonalDispatch is the last local admission after Meter may have waited.
// It serializes with the existing memory/source mutations, then releases every
// SQL lock before provider I/O. A committed event proves this local decision,
// never that bytes were sent or that the provider accepted/cancelled a request.
func (r *Repository) checkPersonalDispatch(ctx context.Context, run Run, attempt Attempt) error {
	if run.PersonalAgent == nil {
		return nil
	}
	if err := validatePersonalLoopPolicy(run); err != nil {
		return err
	}
	if err := validatePersonalDispatchMaterial(run, attempt); err != nil {
		return err
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = checkMemberConfigurationTx(ctx, tx, run); err != nil {
		return err
	}
	binding := run.PersonalAgent
	if binding.ProjectID != "" {
		selected := Scope{WorkspaceID: run.Scope.WorkspaceID, ActorID: run.Scope.ActorID, ProjectID: binding.ProjectID, BranchID: binding.BranchID}
		if err = projectAuthoringAuthority(ctx, tx, selected); err != nil {
			return err
		}
		if err = validateBranch(ctx, tx, selected, true); err != nil {
			return err
		}
	}
	if err = personalAuthority(ctx, tx, run.Scope, true); err != nil {
		return err
	}
	if binding.UseMemories {
		principal := data.Principal{WorkspaceID: run.Scope.WorkspaceID, UserID: run.Scope.ActorID}
		if err = data.LockPersonalAgentContextTx(ctx, tx, principal); err != nil {
			return runtimeDomainError(err)
		}
		material, contextErr := (&data.Store{Pool: r.Pool}).PersonalAgentContextTx(ctx, tx, principal, binding.ProjectID, nil)
		if contextErr != nil {
			return runtimeDomainError(contextErr)
		}
		active := map[string]int64{}
		for _, memory := range material.Memories {
			active[memory.ID] = memory.Revision
		}
		if !personalMemorySourceMapAllowed(attempt.Render.PersonalMemorySources, active) {
			return personalError("PERSONAL_MEMORY_REVOKED", "等待期间引用的个人记忆已失效，原请求未发送")
		}
	} else if len(attempt.Render.PersonalMemorySources) != 0 {
		return personalError("PERSONAL_CONTEXT_UNPROVABLE", "已关闭记忆的请求仍含记忆来源，未发送旧内容")
	}
	if err = r.lockPersonalContextObjectSourcesTx(ctx, tx, run, attempt.Render.Messages, attempt.Render.Sources); err != nil {
		return err
	}
	// Source/project/asset locks precede child and parent Run locks, matching the
	// existing report publication and source-revocation transaction order.
	if err = r.lockPersonalSandboxReportsTx(ctx, tx, run, attempt.Render.PersonalSandboxReports); err != nil {
		return err
	}
	current, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, run.ID))
	if err != nil {
		return err
	}
	if current.Control != "" || current.State != Running {
		return personalError("CONTROL_PENDING", "原个人任务已停止，未发送新请求")
	}
	if current.PlanRevision != run.PlanRevision || current.Goal != run.Goal || current.Budget != run.Budget || !reflect.DeepEqual(current.PersonalAgent, binding) || !reflect.DeepEqual(current.Scope, run.Scope) {
		return personalError("PLAN_SUPERSEDED", "原个人任务范围已变化，未发送旧请求")
	}
	if r.Expired(current) {
		return personalError("BUDGET_BLOCKED", "原个人任务已超过处理时限，未发送新请求")
	}
	var status string
	var request, render []byte
	if err = tx.QueryRow(ctx, `SELECT status,request,render FROM runtime_attempts WHERE operation_id=$1 AND run_id=$2 FOR UPDATE`, attempt.OperationID, run.ID).Scan(&status, &request, &render); err != nil {
		return err
	}
	var savedRequest gateway.Request
	var savedRender PromptRender
	if json.Unmarshal(request, &savedRequest) != nil || json.Unmarshal(render, &savedRender) != nil || status != "dispatching" || string(marshal(savedRequest)) != string(marshal(attempt.Request)) || string(marshal(savedRender)) != string(marshal(attempt.Render)) {
		return personalError("PERSONAL_CONTEXT_UNPROVABLE", "原执行请求或上下文已变化，未替换或重新发送")
	}
	if err = appendEvent(ctx, tx, run.ID, "personal.dispatch.admitted", map[string]any{"operationId": attempt.OperationID, "step": attempt.Step, "promptRenderHash": attempt.Render.Hash, "memorySourceCount": len(attempt.Render.PersonalMemorySources), "reportSourceCount": len(attempt.Render.PersonalSandboxReports), "localAdmissionOnly": true}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
