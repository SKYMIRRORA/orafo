package harness

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"orafo/internal/gateway"
)

func recoveryCall(id, name, arguments string) gateway.ToolCall {
	call := gateway.ToolCall{ID: id, Type: "function"}
	call.Function.Name, call.Function.Arguments = name, arguments
	return call
}

func TestAgentReceiptFrozenCallIdentity(t *testing.T) {
	call := recoveryCall("original", "project_list", `{"query":""}`)
	message := gateway.Message{Role: "tool", ToolCallID: call.ID, Content: `{"items":[]}`}
	result := gateway.Result{ToolCalls: []gateway.ToolCall{call}, ToolMessages: []gateway.Message{message}}
	got, exists, err := agentCallMessage(result, call)
	if err != nil || !exists || !reflect.DeepEqual(got, message) {
		t.Fatalf("original receipt not reused: %+v %v %v", got, exists, err)
	}
	changed := call
	changed.Function.Arguments = `{"query":"changed"}`
	if _, _, err = agentCallMessage(result, changed); err == nil {
		t.Fatal("same call id changed its frozen parameters")
	}
	result.ToolCalls = append(result.ToolCalls, call)
	if _, _, err = agentCallMessage(result, call); err == nil {
		t.Fatal("duplicate original call ids accepted")
	}
}

func TestAgentReplayableCanvasWireAndPolicy(t *testing.T) {
	for _, version := range []int{1, 2} {
		run := Run{CanvasAgent: &CanvasAgentBindingV1{SchemaVersion: version}, Scope: Scope{AllowedTools: canvasToolNamesForVersion(version)}}
		for _, definition := range canvasDefinitionsForVersion(version) {
			for _, name := range []string{definition.Name, strings.ReplaceAll(definition.Name, ".", "_")} {
				if !agentReplayableTool(run, name) {
					t.Fatalf("version %d original tool %s cannot resume", version, name)
				}
			}
		}
		run.Scope.AllowedTools = nil
		if agentReplayableTool(run, "canvas_project_read") {
			t.Fatal("recovery enlarged frozen scope")
		}
	}
}

func durablePersonalAttempt(t *testing.T, calls []gateway.ToolCall) (*Activities, Run, Attempt) {
	t.Helper()
	a, _, principal, _, _ := productionFixture(t)
	_, run := personalTestTurn(t, a, principal, "请列出我的项目", "", "", "")
	return prepareDurablePersonalAttempt(t, a, run, calls)
}

func prepareDurablePersonalAttempt(t *testing.T, a *Activities, run Run, calls []gateway.ToolCall) (*Activities, Run, Attempt) {
	t.Helper()
	var err error
	run, err = a.Repo.Transition(context.Background(), run.ID, Running, "")
	if err != nil {
		t.Fatal(err)
	}
	render, err := a.Repo.compilePersonal(context.Background(), run)
	if err != nil {
		t.Fatal(err)
	}
	op := fmt.Sprintf("%s-step-%04d", run.ID, 1)
	attempt := Attempt{OperationID: op, RunID: run.ID, Step: 1, Status: "dispatching", Render: render,
		Request: gateway.Request{OperationID: op, Modality: "text", Count: 1, MaxOutputTokens: 4000, Messages: render.Messages, Tools: personalSchemas(run.Scope, run.Goal)}}
	if _, err = a.Repo.PrepareAttempt(context.Background(), run, attempt); err != nil {
		t.Fatal(err)
	}
	attempt.Result = gateway.Result{ToolCalls: calls, Outcome: "success", ProviderRequestID: "original-reply", InputTokens: 20, OutputTokens: 12, UsageCertainty: "reported"}
	return a, run, attempt
}

func TestAgentReplyPGResumesWithoutSpoolOrProvider(t *testing.T) {
	first := recoveryCall("first", "project_list", `{"query":""}`)
	second := recoveryCall("second", "project_list", `{"query":"integration"}`)
	a, run, attempt := durablePersonalAttempt(t, []gateway.ToolCall{first, second})
	ctx := context.Background()
	var err error
	attempt, err = a.Repo.persistAgentReply(ctx, run, attempt)
	if err != nil {
		t.Fatal(err)
	}
	before, err := a.Repo.Get(ctx, run.ID)
	if err != nil || before.Step != 0 {
		t.Fatalf("response persistence advanced Run: step=%d err=%v", before.Step, err)
	}
	var budgetState string
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT status FROM runtime_budget WHERE operation_id=$1`, attempt.OperationID).Scan(&budgetState); err != nil || budgetState != "reserved" {
		t.Fatalf("response prematurely settled budget: %s %v", budgetState, err)
	}
	firstMessage, err := a.executeDurableAgentTool(ctx, run, attempt, first)
	if err != nil || firstMessage.Content == "" {
		t.Fatal(firstMessage, err)
	}
	var providerCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		providerCalls.Add(1)
		http.Error(w, "must never regenerate original response", 500)
	}))
	defer server.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: server.URL, Model: "synthetic-only", AllowHTTP: true}, Client: server.Client()}
	a.SpoolRoot = t.TempDir() // a replacement worker with no original local spool
	step, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || step.Outcome != "continue" {
		t.Fatalf("original response recovery failed: %+v %v", step, err)
	}
	stored, err := a.Repo.Attempt(ctx, attempt.OperationID)
	if err != nil || stored.Status != "succeeded" || len(stored.Result.ToolMessages) != 2 || providerCalls.Load() != 0 {
		t.Fatalf("receipt recovery changed calls/results: %+v provider=%d err=%v", stored, providerCalls.Load(), err)
	}
	if !reflect.DeepEqual(stored.Result.ToolMessages[0], firstMessage) {
		t.Fatal("completed tool observation changed during recovery")
	}
	var receipts int
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_events WHERE run_id=$1 AND event_type='agent.tool.receipt'`, run.ID).Scan(&receipts); err != nil || receipts != 2 {
		t.Fatalf("duplicate or missing original tool receipts: %d %v", receipts, err)
	}
	// A repeated activity is already terminal and must not append observations.
	if _, err = a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1}); err != nil || providerCalls.Load() != 0 {
		t.Fatal("terminal operation reissued provider", err)
	}
}

func TestAgentReplyPGCannotRewriteOrRestorePurgedSource(t *testing.T) {
	call := recoveryCall("first", "project_list", `{"query":""}`)
	a, run, attempt := durablePersonalAttempt(t, []gateway.ToolCall{call})
	ctx := context.Background()
	saved, err := a.Repo.persistAgentReply(ctx, run, attempt)
	if err != nil {
		t.Fatal(err)
	}
	changed := saved
	changed.Result.Text = "replacement response"
	if _, err = a.Repo.persistAgentReply(ctx, run, changed); err == nil {
		t.Fatal("original provider reply was overwritten")
	}
	changedRun := run
	changedRun.PlanRevision++
	if _, err = a.Repo.persistAgentReply(ctx, changedRun, saved); err == nil {
		t.Fatal("receipt adopted into another plan revision")
	}
	if _, err = a.Repo.Pool.Exec(ctx, `INSERT INTO runtime_payload_purge(operation_id,run_id) VALUES($1,$2)`, attempt.OperationID, run.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Repo.persistAgentReply(ctx, run, saved); err == nil {
		t.Fatal("purged provider reply restored")
	}
	if _, err = a.Repo.saveAgentToolMessage(ctx, run, saved, call, gateway.Message{Role: "tool", ToolCallID: call.ID, Content: "revoked derived content"}); err == nil {
		t.Fatal("purged tool payload restored")
	}
}

func TestAgentReplyPGUnavailableToolIsKnownDenial(t *testing.T) {
	call := recoveryCall("denied-original", "unavailable_shell", `{"command":"never execute"}`)
	a, run, attempt := durablePersonalAttempt(t, []gateway.ToolCall{call})
	ctx := context.Background()
	var err error
	attempt, err = a.Repo.persistAgentReply(ctx, run, attempt)
	if err != nil {
		t.Fatal(err)
	}
	message, err := a.executeDurableAgentTool(ctx, run, attempt, call)
	if err != nil || !strings.Contains(message.Content, "denied") {
		t.Fatalf("known denial became an uncertain operation: %+v %v", message, err)
	}
	replayed, err := a.executeDurableAgentTool(ctx, run, attempt, call)
	if err != nil || !reflect.DeepEqual(replayed, message) {
		t.Fatal("original denial was not replayable", err)
	}
	stored, err := a.Repo.Attempt(ctx, attempt.OperationID)
	if err != nil || stored.Status != "response_received" || len(stored.Result.ToolMessages) != 1 {
		t.Fatal("denied tool lost original response", stored, err)
	}
}

func TestAgentReplyPGToolStorageFaultKeepsOriginalReply(t *testing.T) {
	call := recoveryCall("original-read", "project_list", `{"query":""}`)
	a, run, attempt := durablePersonalAttempt(t, []gateway.ToolCall{call})
	ctx := context.Background()
	var err error
	attempt, err = a.Repo.persistAgentReply(ctx, run, attempt)
	if err != nil {
		t.Fatal(err)
	}
	// An actual database read failure must not become a permanent tool denial.
	if _, err = a.Repo.Pool.Exec(ctx, `ALTER TABLE projects RENAME TO projects_temporarily_unavailable`); err != nil {
		t.Fatal(err)
	}
	_, toolErr := a.executeDurableAgentTool(ctx, run, attempt, call)
	if _, err = a.Repo.Pool.Exec(ctx, `ALTER TABLE projects_temporarily_unavailable RENAME TO projects`); err != nil {
		t.Fatal(err)
	}
	if toolErr == nil {
		t.Fatal("storage fault was recorded as a known denial")
	}
	stored, err := a.Repo.Attempt(ctx, attempt.OperationID)
	if err != nil || stored.Status != "response_received" || len(stored.Result.ToolMessages) != 0 {
		t.Fatalf("storage fault consumed the original call: %+v %v", stored, err)
	}
	message, err := a.executeDurableAgentTool(ctx, run, attempt, call)
	if err != nil || message.Content == "" || strings.Contains(message.Content, `"outcome":"denied"`) {
		t.Fatalf("original call did not recover after storage repair: %+v %v", message, err)
	}
}

func TestAgentReplyPGProjectAuthorityStorageFaultIsRecoverable(t *testing.T) {
	a, _, principal, project, create := productionFixture(t)
	target := create("需要读取的原文")
	_, run := personalTestTurn(t, a, principal, "请读取当前卡片的完整原文", project.ID, project.BranchID, target)
	call := recoveryCall("original-object", "current_object_read", string(marshal(map[string]any{"objectId": target, "expectedRevision": 1, "offset": 0, "limit": 4000})))
	a, run, attempt := prepareDurablePersonalAttempt(t, a, run, []gateway.ToolCall{call})
	ctx := context.Background()
	var err error
	attempt, err = a.Repo.persistAgentReply(ctx, run, attempt)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.Repo.Pool.Exec(ctx, `ALTER TABLE projects RENAME TO projects_temporarily_unavailable`); err != nil {
		t.Fatal(err)
	}
	_, toolErr := a.executeDurableAgentTool(ctx, run, attempt, call)
	if _, err = a.Repo.Pool.Exec(ctx, `ALTER TABLE projects_temporarily_unavailable RENAME TO projects`); err != nil {
		t.Fatal(err)
	}
	if toolErr == nil {
		t.Fatal("database outage falsely proved revoked project authority")
	}
	stored, err := a.Repo.Attempt(ctx, attempt.OperationID)
	if err != nil || stored.Status != "response_received" || len(stored.Result.ToolMessages) != 0 {
		t.Fatalf("uncertain authorization read consumed original call: %+v %v", stored, err)
	}
	message, err := a.executeDurableAgentTool(ctx, run, attempt, call)
	if err != nil || !strings.Contains(message.Content, "需要读取的原文") {
		t.Fatalf("original object call did not resume: %+v %v", message, err)
	}
}

func TestAgentReplyPGDatabaseWriteFaultFallsBackToOriginalSpool(t *testing.T) {
	a, run, attempt := durablePersonalAttempt(t, nil)
	ctx := context.Background()
	a.SpoolRoot = t.TempDir()
	attempt.Result.Text = "原回复仍可恢复"
	if _, err := a.Repo.Pool.Exec(ctx, `ALTER TABLE runtime_attempts RENAME TO runtime_attempts_temporarily_unavailable`); err != nil {
		t.Fatal(err)
	}
	_, storageErr := a.finishProviderResponse(ctx, run, attempt, attempt.Result, nil)
	if _, err := a.Repo.Pool.Exec(ctx, `ALTER TABLE runtime_attempts_temporarily_unavailable RENAME TO runtime_attempts`); err != nil {
		t.Fatal(err)
	}
	if storageErr == nil {
		t.Fatal("database write fault was hidden")
	}
	saved, err := a.loadSpool(attempt.OperationID)
	if err != nil || saved.Text != attempt.Result.Text || saved.ProviderRequestID != attempt.Result.ProviderRequestID {
		t.Fatalf("complete original response lost on database fault: %+v %v", saved, err)
	}
	var providerCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		providerCalls.Add(1)
		http.Error(w, "must recover original response", 500)
	}))
	defer server.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: server.URL, Model: "synthetic-only", AllowHTTP: true}, Client: server.Client()}
	step, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || step.Outcome != "completed" || providerCalls.Load() != 0 {
		t.Fatalf("original local receipt did not recover: %+v calls=%d %v", step, providerCalls.Load(), err)
	}
}
