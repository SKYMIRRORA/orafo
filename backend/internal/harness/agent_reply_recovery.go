package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"orafo/internal/domain"
	"orafo/internal/gateway"
)

// A policy is frozen in the existing binding. Old Runs keep their original
// finalization strategy; current authorization and source revocation still apply.
func agentDurableLoop(run Run) bool {
	return run.PersonalAgent != nil && run.PersonalAgent.LoopPolicyVersion == 1 ||
		run.CanvasAgent != nil && run.CanvasAgent.LoopPolicyVersion == 1
}

func agentReplyDigest(result gateway.Result) string {
	result.ToolMessages = nil // progressively stored observations are separate
	return collaborationHash(result)
}

func agentReceiptError(message string) error {
	return &RuntimeError{"AGENT_RECEIPT_CONFLICT", message}
}

// persistAgentReply retains the actual response before tools, without advancing
// the Run step or settling its budget. Both facts remain owned by Settle.
func (r *Repository) persistAgentReply(ctx context.Context, run Run, incoming Attempt) (Attempt, error) {
	if !agentDurableLoop(run) || len(incoming.Result.Artifacts) > 0 {
		return incoming, nil // binary output must first pass the original validator
	}
	if incoming.RunID != run.ID || incoming.Step < 1 ||
		incoming.OperationID != fmt.Sprintf("%s-step-%04d", run.ID, incoming.Step) {
		return incoming, agentReceiptError("回复必须属于原运行、步骤和操作")
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return incoming, err
	}
	defer tx.Rollback(ctx)
	var revision int64
	if err = tx.QueryRow(ctx, `SELECT plan_revision FROM runtime_runs WHERE id=$1 FOR UPDATE`, run.ID).Scan(&revision); err != nil {
		return incoming, err
	}
	if revision != run.PlanRevision {
		return incoming, agentReceiptError("原执行计划已变化，保留原回复并停止工具")
	}
	var deleted bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_payload_purge WHERE operation_id=$1)`, incoming.OperationID).Scan(&deleted); err != nil {
		return incoming, err
	}
	if deleted {
		return incoming, &RuntimeError{"SOURCE_DELETED", "原回复来源已撤回，不恢复已删除正文"}
	}
	var status string
	var raw []byte
	if err = tx.QueryRow(ctx, `SELECT status,result FROM runtime_attempts WHERE operation_id=$1 AND run_id=$2 AND step=$3 FOR UPDATE`, incoming.OperationID, run.ID, incoming.Step).Scan(&status, &raw); err != nil {
		return incoming, err
	}
	if status == "succeeded" || status == "failed" {
		return incoming, agentReceiptError("原步骤已经收口，不重新执行工具")
	}
	if status == "response_received" {
		var saved gateway.Result
		if json.Unmarshal(raw, &saved) != nil || agentReplyDigest(saved) != agentReplyDigest(incoming.Result) {
			return incoming, agentReceiptError("同一操作不能更换已收到的模型回复")
		}
		incoming.Status, incoming.Result = status, saved
		return incoming, tx.Commit(ctx)
	}
	if status != "dispatching" && status != "unknown_outcome" {
		return incoming, agentReceiptError("原步骤不在可保存完整回复的阶段")
	}
	if len(incoming.Result.ToolMessages) != 0 {
		return incoming, agentReceiptError("新收到的模型回复不能预置工具执行结果")
	}
	if _, err = tx.Exec(ctx, `UPDATE runtime_attempts SET status='response_received',result=$2,error=NULL,updated_at=now() WHERE operation_id=$1`, incoming.OperationID, marshal(incoming.Result)); err != nil {
		return incoming, err
	}
	if err = appendEvent(ctx, tx, run.ID, "agent.response_received", map[string]any{
		"operationId": incoming.OperationID, "step": incoming.Step,
		"responseDigest": agentReplyDigest(incoming.Result), "toolCount": len(incoming.Result.ToolCalls),
	}); err != nil {
		return incoming, err
	}
	incoming.Status = "response_received"
	return incoming, tx.Commit(ctx)
}

func agentCallMessage(result gateway.Result, call gateway.ToolCall) (gateway.Message, bool, error) {
	var found *gateway.ToolCall
	for i := range result.ToolCalls {
		if result.ToolCalls[i].ID == call.ID {
			if found != nil {
				return gateway.Message{}, false, agentReceiptError("原回复工具调用编号重复")
			}
			found = &result.ToolCalls[i]
		}
	}
	if found == nil || call.ID == "" || !reflect.DeepEqual(*found, call) {
		return gateway.Message{}, false, agentReceiptError("工具必须匹配原回复中的完整调用")
	}
	for _, message := range result.ToolMessages {
		if message.ToolCallID == call.ID {
			return message, true, nil
		}
	}
	return gateway.Message{}, false, nil
}

// Each current assistant tool either reads or creates a proposal/inspection with
// its original deterministic call/child identity. No tool here directly approves
// paid generation. New tools must be reviewed before becoming resumable.
func agentReplayableTool(run Run, name string) bool {
	if run.PersonalAgent != nil {
		switch name {
		case "project_list", "current_project_read", "current_objects_list", "current_object_read",
			"conversation_history_read", "current_runs_read", "personal_memory_search",
			"sandbox_report_read", "sandbox_inspect", "image_propose":
			return true
		}
	}
	if run.CanvasAgent != nil {
		for _, definition := range canvasDefinitionsForVersion(run.CanvasAgent.SchemaVersion) {
			if run.Scope.AllowsTool(definition.Name) && (name == definition.Name || name == strings.ReplaceAll(definition.Name, ".", "_")) {
				return true
			}
		}
	}
	return false
}

func (r *Repository) saveAgentToolMessage(ctx context.Context, run Run, attempt Attempt, call gateway.ToolCall, message gateway.Message) (gateway.Message, error) {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return message, err
	}
	defer tx.Rollback(ctx)
	var revision int64
	if err = tx.QueryRow(ctx, `SELECT plan_revision FROM runtime_runs WHERE id=$1 FOR UPDATE`, run.ID).Scan(&revision); err != nil {
		return message, err
	}
	if revision != run.PlanRevision {
		return message, agentReceiptError("工具回执不能写入已变更的计划")
	}
	var deleted bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_payload_purge WHERE operation_id=$1)`, attempt.OperationID).Scan(&deleted); err != nil {
		return message, err
	}
	if deleted {
		return message, &RuntimeError{"SOURCE_DELETED", "原来源已撤回，不重新保存派生工具正文"}
	}
	var status string
	var raw []byte
	if err = tx.QueryRow(ctx, `SELECT status,result FROM runtime_attempts WHERE operation_id=$1 AND run_id=$2 AND step=$3 FOR UPDATE`, attempt.OperationID, run.ID, attempt.Step).Scan(&status, &raw); err != nil {
		return message, err
	}
	if status != "response_received" {
		return message, agentReceiptError("工具回执只能追加到原完整回复")
	}
	var result gateway.Result
	if json.Unmarshal(raw, &result) != nil {
		return message, agentReceiptError("原回复无法核对")
	}
	old, exists, err := agentCallMessage(result, call)
	if err != nil {
		return message, err
	}
	if exists {
		return old, tx.Commit(ctx)
	}
	if message.Role != "tool" || message.ToolCallID != call.ID {
		return message, agentReceiptError("工具回执身份不匹配")
	}
	result.ToolMessages = append(result.ToolMessages, message)
	if _, err = tx.Exec(ctx, `UPDATE runtime_attempts SET result=$2,updated_at=now() WHERE operation_id=$1`, attempt.OperationID, marshal(result)); err != nil {
		return message, err
	}
	if err = appendEvent(ctx, tx, run.ID, "agent.tool.receipt", map[string]any{
		"operationId": attempt.OperationID, "step": attempt.Step, "callId": call.ID,
		"tool": call.Function.Name, "resultDigest": collaborationHash(message),
	}); err != nil {
		return message, err
	}
	return message, tx.Commit(ctx)
}

func (a *Activities) executeDurableAgentTool(ctx context.Context, run Run, attempt Attempt, call gateway.ToolCall) (gateway.Message, error) {
	saved, err := a.Repo.Attempt(ctx, attempt.OperationID)
	if err != nil {
		return gateway.Message{}, err
	}
	if saved.RunID != run.ID || saved.Step != attempt.Step || saved.Status != "response_received" {
		return gateway.Message{}, agentReceiptError("原工具步骤无法恢复")
	}
	if message, exists, err := agentCallMessage(saved.Result, call); err != nil || exists {
		return message, err
	}
	if !agentReplayableTool(run, call.Function.Name) {
		// A fully received but unavailable tool request is a known denial,
		// not an uncertain provider result. Keep it in the conversation so the
		// next already-budgeted step can answer without invoking the tool.
		message := gateway.Message{Role: "tool", ToolCallID: call.ID, Content: string(marshal(map[string]any{
			"outcome": "denied", "reason": "该工具不在原助手可恢复的授权范围；未执行",
		}))}
		return a.Repo.saveAgentToolMessage(ctx, run, attempt, call, message)
	}
	var message gateway.Message
	if run.PersonalAgent != nil {
		message, err = a.executePersonalTool(ctx, run, call)
	} else if run.CanvasAgent != nil {
		if canvasActionName(call.Function.Name) == "canvas.generation.propose" && canvasHasImageProposal(saved.Result.ToolMessages) {
			err = &RuntimeError{"CANVAS_IMAGE_LIMIT", "本轮已有单张图片提案，不重复准备"}
		} else {
			message, err = a.executeCanvasAgentTool(ctx, run, call)
		}
	} else {
		return message, agentReceiptError("原运行不是受支持的助手")
	}
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return message, err // uncertainty is not a durable denial
		}
		var runtime *RuntimeError
		var rejected *domain.Error
		if !errors.As(err, &runtime) && !errors.As(err, &rejected) {
			// A storage/transport fault does not prove the original tool was
			// denied. Preserve the received reply for original-ID recovery.
			return message, err
		}
		reason := err.Error()
		if run.CanvasAgent != nil {
			reason = safeCanvasToolError(err)
		}
		message = gateway.Message{Role: "tool", ToolCallID: call.ID, Content: string(marshal(map[string]any{"outcome": "denied", "reason": reason}))}
	}
	return a.Repo.saveAgentToolMessage(ctx, run, attempt, call, message)
}
