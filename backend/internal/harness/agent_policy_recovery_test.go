package harness

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/gateway"
)

func TestAgentPolicyPGSpoolRecoveryRetainsUnknownAndAcceptsLegacy(t *testing.T) {
	for _, profile := range []string{"personal", "canvas"} {
		for _, payload := range []string{"text", "tool"} {
			t.Run(profile+"/"+payload, func(t *testing.T) {
				a, store, principal, project, create := productionFixture(t)
				ctx := context.Background()
				var run Run
				if profile == "personal" {
					_, run = personalTestTurn(t, a, principal, "列出项目后讨论，不制作", "", "", "")
					legacyTools := []string{"project_list", "current_project_read", "current_runs_read", "image_propose", "personal_memory_search"}
					if _, err := store.Pool.Exec(ctx, `UPDATE runtime_runs SET data=jsonb_set(jsonb_set(data,'{personalAgent,loopPolicyVersion}','0'::jsonb),'{scope,allowedTools}',$2::jsonb) WHERE id=$1`, run.ID, marshal(legacyTools)); err != nil {
						t.Fatal(err)
					}
				} else {
					target, id := create("原节点正文"), uuid.NewString()
					run = Run{ID: id, SessionID: id, CanvasAgent: &CanvasAgentBindingV1{SchemaVersion: 2, Mode: "general"}, Scope: Scope{WorkspaceID: principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: principal.UserID, ObjectIDs: []string{target}, AllowedTools: canvasToolNamesForVersion(2)}, Goal: "只讨论当前节点，不改稿", Modality: "text", Mode: "discuss", Budget: canvasAgentBudget(), TargetSnapshot: &TargetSnapshot{SchemaVersion: 1, EntityID: target, Revision: 1}}
					if err := a.Repo.Create(ctx, run); err != nil {
						t.Fatal(err)
					}
				}
				var err error
				run, err = a.Repo.Transition(ctx, run.ID, Running, "")
				if err != nil {
					t.Fatal(err)
				}
				var render PromptRender
				var tools []any
				if profile == "personal" {
					render, err = a.Repo.compilePersonal(ctx, run)
					tools = personalSchemas(run.Scope, run.Goal)
				} else {
					render, err = a.Repo.compileCanvasAgent(ctx, run)
					tools = canvasAgentSchemas(run.Scope)
				}
				if err != nil {
					t.Fatal(err)
				}
				op := fmt.Sprintf("%s-step-%04d", run.ID, 1)
				attempt := Attempt{OperationID: op, RunID: run.ID, Step: 1, Status: "dispatching", Render: render, Request: gateway.Request{OperationID: op, Modality: "text", Count: 1, MaxOutputTokens: run.Budget.MaxOutputTokens, Messages: render.Messages, Tools: tools}}
				if owned, err := a.Repo.PrepareAttempt(ctx, run, attempt); err != nil || !owned {
					t.Fatal("original valid legacy attempt not prepared", owned, err)
				}
				result := gateway.Result{Text: "原模型答复保留", InputTokens: 20, OutputTokens: 12, UsageCertainty: "reported", ProviderRequestID: "original-spool-response"}
				if profile == "canvas" {
					result.Text = `{"reply":"原模型答复保留","proposal":null,"issues":[]}`
				}
				if payload == "tool" {
					name, args := "project_list", `{"query":""}`
					if profile == "canvas" {
						name, args = "canvas_project_read", `{}`
					}
					result.ToolCalls = []gateway.ToolCall{recoveryCall("original-unexecuted", name, args)}
				}
				a.SpoolRoot = t.TempDir()
				if err := a.saveSpool(op, result); err != nil {
					t.Fatal(err)
				}
				path := "{personalAgent,loopPolicyVersion}"
				if profile == "canvas" {
					path = "{canvasAgent,loopPolicyVersion}"
				}
				setPolicy := func(version int) {
					t.Helper()
					if _, err := store.Pool.Exec(ctx, `UPDATE runtime_runs SET data=jsonb_set(data,$2::text[],$3::jsonb) WHERE id=$1`, run.ID, path, fmt.Sprint(version)); err != nil {
						t.Fatal(err)
					}
				}
				setPolicy(2)
				var providerCalls atomic.Int32
				provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					providerCalls.Add(1)
					http.Error(w, "must retain original spool", 500)
				}))
				defer provider.Close()
				a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL, Model: "synthetic-policy-recovery", AllowHTTP: true}, Client: provider.Client()}
				for replay := 0; replay < 2; replay++ {
					step, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
					if err != nil || step.Outcome != "requires_input" || providerCalls.Load() != 0 || !strings.Contains(step.Reason, "PERSONAL_LOOP_POLICY_INVALID") && !strings.Contains(step.Reason, "CANVAS_AGENT_SCOPE_CONFLICT") {
						t.Fatal("unknown policy finalized, executed or resent", step, err, providerCalls.Load())
					}
				}
				original, err := a.loadSpool(op)
				if err != nil || agentReplyDigest(original) != agentReplyDigest(result) {
					t.Fatal("original provider reply or usage was replaced", original, err)
				}
				stored, err := a.Repo.Attempt(ctx, op)
				if err != nil || len(stored.Result.ToolMessages) != 0 || stored.Status != "dispatching" {
					t.Fatal("unsupported policy consumed original attempt", stored.Status, stored.Result.ToolMessages, err)
				}
				// Restoring the supported original policy permits only the original
				// spool's normal legacy completion, never a provider regeneration.
				setPolicy(0)
				step, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
				want := "completed"
				if payload == "tool" {
					want = "continue"
				}
				if err != nil || step.Outcome != want || providerCalls.Load() != 0 {
					t.Fatal("supported original legacy policy did not recover", step, err, providerCalls.Load())
				}
				if profile == "canvas" {
					var units int64
					if err := store.Pool.QueryRow(ctx, `SELECT COALESCE(sum(units),0) FROM provider_usage WHERE run_id=$1 AND modality='text'`, run.ID).Scan(&units); err != nil || units != 32 {
						t.Fatal("reported usage lost or duplicated on policy stop", units, err)
					}
				}
			})
		}
	}
}
