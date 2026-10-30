package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"net/http"
	"net/http/httptest"
	"orafo/internal/gateway"
	"sync/atomic"
	"testing"
)

// An active loopback channel always says YES; ordinary paths must never ask it.
func decisionSafetyGateway(t *testing.T) (*gateway.Gateway, *atomic.Int32) {
	t.Helper()
	t.Setenv("ORAFO_DECISION_ENABLED", "true")
	calls := new(atomic.Int32)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		json.NewEncoder(w).Encode(map[string]any{"model": "decision-model-preview", "request_id": "fixture-yes", "answers": map[string]any{"propose": map[string]any{"type": "noul", "noul": 1}, "next_tool": map[string]any{"type": "choice", "choice": "collaboration_context_read"}}})
	}))
	t.Cleanup(server.Close)
	g := &gateway.Gateway{Decision: gateway.Channel{Endpoint: server.URL + "/compatible-mode/v1/systemone", Model: "decision-model-preview", APIKey: "explicit-loopback-only", AllowHTTP: true}, DecisionProvider: "bailian", Client: server.Client(), DecisionPriceVersion: "decision-safety-loopback-v1", DecisionInputCreditsPerMillion: 1}
	if !g.DecisionAvailable() {
		t.Fatal("negative-control channel must be configured and priced before testing ordinary-path isolation")
	}
	return g, calls
}
func TestDecisionSafetyPGCanvasYesCannotReplaceOriginalIntent(t *testing.T) {
	a, _, p, project, create := productionFixture(t)
	target := create("Original target")
	g, calls := decisionSafetyGateway(t)
	a.Gateway = g
	service := personalTestService(t, a, p)
	ctx := context.Background()
	for _, kind := range []string{"object_text", "image_generation"} {
		t.Run(kind, func(t *testing.T) {
			response := personalHTTP(t, service, "POST", "/canvas-agent/runs", map[string]any{"id": uuid.NewString(), "projectId": project.ID, "branchId": project.BranchID, "targetObjectId": target, "instruction": "我们先讨论一下当前画面，可以吗？", "mode": "general"}, "")
			if response.Code != 202 {
				t.Fatal(response.Code, response.Body.String())
			}
			var run Run
			if e := json.Unmarshal(response.Body.Bytes(), &run); e != nil {
				t.Fatal(e)
			}
			run, e := a.Repo.Transition(ctx, run.ID, Running, "")
			if e != nil {
				t.Fatal(e)
			}
			var call gateway.ToolCall
			expected := "CANVAS_ACTION_INTENT_REQUIRED"
			if kind == "object_text" {
				call = canvasToolTestCall("canvas.object.propose", map[string]any{"title": "Unauthorized change", "prompt": "Changed body"})
			} else {
				call = canvasToolTestCall("canvas.generation.propose", map[string]any{"prompt": "Unauthorized image", "model": "image-01", "size": "1024x1024"})
				expected = "CANVAS_IMAGE_INTENT_REQUIRED"
			}
			_, e = a.executeCanvasActionTool(ctx, run, call)
			runtimeError, ok := e.(*RuntimeError)
			if !ok || runtimeError.Code != expected {
				t.Fatal("discussion escaped deterministic intent gate", kind, e)
			}
			if calls.Load() != 0 {
				t.Fatal("intent gate consulted an unquoted YES decision", calls.Load())
			}
		})
	}
}
func TestDecisionSafetyPGCollaborationOriginalReplyRecoveryNeverDispatchesDecision(t *testing.T) {
	a, scope, plan := collaborationControlFixture(t)
	decision, decisionCalls := decisionSafetyGateway(t)
	a.Gateway = decision
	ctx := context.Background()
	run := collaborationActivate(t, a, plan)
	c, e := a.Repo.CollaborationContext(ctx, run)
	if e != nil {
		t.Fatal(e)
	}
	render, e := compileCollaborationPrompt(run, c, nil)
	if e != nil {
		t.Fatal(e)
	}
	op := fmt.Sprintf("%s-step-%04d", run.ID, 1)
	attempt := Attempt{RunID: run.ID, OperationID: op, Step: 1, MethodConfigurationID: c.Prepared.ConfigurationID, Render: render, Request: gateway.Request{OperationID: op, Modality: "text", Count: 1, MaxOutputTokens: run.Budget.MaxOutputTokens, Messages: render.Messages, Tools: collaborationSchemas(run.Scope)}}
	if started, e := a.Repo.PrepareAttempt(ctx, run, attempt); e != nil || !started {
		t.Fatal(started, e)
	}
	attempt.Result = gateway.Result{Outcome: "confirmed_succeeded", ToolCalls: []gateway.ToolCall{collaborationCall("read-source", "collaboration_context_read", `{}`), collaborationCall("read-web", "web_read", `{"index":0}`)}, ProviderRequestID: "explicit-component-fixture-original-reply", InputTokens: 10, OutputTokens: 5, UsageCertainty: "reported"}
	toolCalls := 0
	a.CollaborationTools = &CollaborationToolExecutor{Execute: func(_ context.Context, _ Scope, intent CollaborationToolIntent) (json.RawMessage, error) {
		toolCalls++
		if toolCalls == 1 {
			return nil, fmt.Errorf("explicit component fixture original GET transport interrupted")
		}
		if !intent.ResumeOnly || !intent.LocalAdmissionRetry {
			t.Fatal("original tool claim was replaced")
		}
		return marshal(map[string]any{"status": "succeeded", "actual": "original fixture reply"}), nil
	}}
	step, e := a.finalizeCollaboration(ctx, run, attempt)
	if e != nil || step.Outcome != "requires_input" {
		t.Fatal(step, e)
	}
	saved, e := a.Repo.Attempt(ctx, op)
	if e != nil || saved.Status != "response_received" || saved.Result.ProviderRequestID != attempt.Result.ProviderRequestID {
		t.Fatal("original provider reply was not durable", saved.Status, e)
	}
	if unresolved, e := invocationUnresolved(ctx, a.Repo.Pool, run.ID); e != nil || unresolved {
		t.Fatal("known model reply mistaken for unknown provider", unresolved, e)
	}
	if _, e = a.Repo.Transition(ctx, run.ID, WaitingInput, "pending original tool"); e != nil {
		t.Fatal(e)
	}
	plan, e = a.Repo.AcceptCollaborationInput(ctx, ProductionInput{MessageID: uuid.NewString(), PlanID: plan.ID, ActorID: scope.ActorID, Kind: "resume", ExpectedPlanRevision: plan.Revision})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = a.Repo.Transition(ctx, run.ID, Running, ""); e != nil {
		t.Fatal(e)
	}
	restarted := *a
	restarted.Repo = NewRepository(a.Repo.Pool)
	restarted.SpoolRoot = t.TempDir()
	restarted.Gateway = decision // Even an explicitly configured Decision channel must stay unused in recovery.
	step, e = restarted.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if e != nil || step.Outcome != "continue" || toolCalls != 2 {
		t.Fatal("pending reply not recovered from DB", step, e, toolCalls)
	}
	saved, e = a.Repo.Attempt(ctx, op)
	if e != nil || saved.Status != "succeeded" || saved.Result.ProviderRequestID != attempt.Result.ProviderRequestID {
		t.Fatal("recovery changed provider identity", saved, e)
	}
	var calls int
	if e = a.Repo.Pool.QueryRow(ctx, `SELECT used_calls FROM collaboration_plans WHERE plan_id=$1`, plan.ID).Scan(&calls); e != nil || calls != 1 {
		t.Fatal("resume consumed a new model reservation", calls, e)
	}
	if decisionCalls.Load() != 0 {
		t.Fatal("original-response recovery created unquoted decision calls", decisionCalls.Load())
	}
}
