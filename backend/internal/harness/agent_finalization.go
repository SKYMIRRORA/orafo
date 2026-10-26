package harness

import (
	"orafo/internal/gateway"
	"strings"
)

const agentLoopPolicyVersion = 1

// Only newly admitted bindings opt in. Existing Runs keep their original tool
// contract; recovering a prepared attempt never recompiles its request.
func agentLoopVersion(run Run) int {
	version := 0
	if run.PersonalAgent != nil {
		version = run.PersonalAgent.LoopPolicyVersion
	} else if run.CanvasAgent != nil {
		version = run.CanvasAgent.LoopPolicyVersion
	}
	return version
}

func agentFinalStep(run Run, step int) bool {
	return agentLoopVersion(run) == agentLoopPolicyVersion && run.Modality == "text" && step > 0 && step == run.Budget.MaxSteps
}

// Artifacts are excluded from gateway.Result JSON. Reject before durable reply
// projection could erase their presence and accidentally admit a text answer.
func rejectAgentDirectArtifacts(run Run, attempt *Attempt) bool {
	if agentLoopVersion(run) != agentLoopPolicyVersion || len(attempt.Result.Artifacts) == 0 && len(attempt.Result.ArtifactRefs) == 0 {
		return false
	}
	code := "PERSONAL_AGENT_REPLY_INVALID"
	if run.CanvasAgent != nil {
		code = "CANVAS_AGENT_REPLY_INVALID"
	}
	attempt.Status = "failed"
	attempt.Result.Outcome = "confirmed_failed"
	attempt.Error = &gateway.Error{Code: code, Message: "文字助手不能直接产生媒体，原供应商结果已保留，未执行工具或登记素材。", Certainty: "confirmed_failed"}
	return true
}

// Call identity is required before a per-call receipt can be meaningful. Keep
// the persisted raw reply, but do not retry this irreparable response shape.
// An ordinary out-of-scope tool name is different: it receives a known denial.
func rejectAgentToolCallShape(run Run, attempt *Attempt) bool {
	if agentLoopVersion(run) != agentLoopPolicyVersion {
		return false
	}
	seen := map[string]bool{}
	for _, call := range attempt.Result.ToolCalls {
		if strings.TrimSpace(call.ID) == "" || len(call.ID) > 200 || call.Type != "function" || seen[call.ID] {
			attempt.Status = "failed"
			attempt.Result.Outcome = "confirmed_failed"
			attempt.Error = &gateway.Error{Code: "AGENT_TOOL_CALL_INVALID", Message: "原模型回复的工具调用身份不完整或重复，平台未执行工具；原回复已保留，没有追加调用。", Certainty: "confirmed_failed"}
			return true
		}
		seen[call.ID] = true
	}
	return false
}

func agentToolsForStep(run Run, step int, tools []any) []any {
	if agentFinalStep(run, step) {
		return nil
	}
	return tools
}

func upsertAgentToolMessage(messages []gateway.Message, receipt gateway.Message) []gateway.Message {
	for i := range messages {
		if messages[i].Role == "tool" && messages[i].ToolCallID == receipt.ToolCallID {
			messages[i] = receipt
			return messages
		}
	}
	return append(messages, receipt)
}

// A provider can still return a tool call with no tools offered. Keep its raw
// reply in the original spool and the original result, record local no-execute
// receipts, and stop before any tool or sink. This is not a repaired model reply
// or a successful completion of the user's objective, and costs no extra call.
func rejectAgentFinalTools(run Run, attempt *Attempt) bool {
	if !agentFinalStep(run, attempt.Step) || len(attempt.Result.ToolCalls) == 0 {
		return false
	}
	receipts := make([]gateway.Message, 0, len(attempt.Result.ToolCalls))
	for _, call := range attempt.Result.ToolCalls {
		receipts = append(receipts, gateway.Message{Role: "tool", ToolCallID: call.ID, Content: string(marshal(map[string]any{"outcome": "not_executed", "code": "AGENT_FINALIZATION_INCOMPLETE", "reason": "原预算最后一步只收尾，不执行新工具；原回执已保留"}))})
	}
	attempt.Result.ToolMessages = receipts
	attempt.Result.Outcome = "agent_finalization_incomplete"
	attempt.Status = "failed"
	attempt.Error = &gateway.Error{Code: "AGENT_FINALIZATION_INCOMPLETE", Message: "本轮已到原步骤上限，模型仍请求新工具，平台未执行。原答复、读取记录和未完成调用已保留；没有追加模型调用。", Certainty: "confirmed_failed"}
	return true
}
