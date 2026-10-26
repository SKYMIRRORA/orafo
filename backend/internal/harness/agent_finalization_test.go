package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/gateway"
)

func TestAgentFinalizationPolicyKeepsLegacyAndNonAgentTools(t *testing.T) {
	tools := []any{map[string]any{"type": "function"}}
	for _, profile := range []string{"personal", "canvas", "ordinary"} {
		for _, version := range []int{0, 1} {
			for _, step := range []int{0, 5, 6, 7} {
				run := Run{Modality: "text", Budget: Budget{MaxSteps: 6}}
				switch profile {
				case "personal":
					run.PersonalAgent = &PersonalAgentBindingV1{LoopPolicyVersion: version}
				case "canvas":
					run.CanvasAgent = &CanvasAgentBindingV1{LoopPolicyVersion: version}
				}
				final := version == 1 && profile != "ordinary" && step == 6
				got := agentToolsForStep(run, step, tools)
				if agentFinalStep(run, step) != final || final && got != nil || !final && !reflect.DeepEqual(got, tools) {
					t.Fatalf("profile=%s version=%d step=%d final=%v tools=%v", profile, version, step, final, got)
				}
			}
		}
	}
}

func TestAgentFinalizationRejectsUnsolicitedCallsWithoutRewritingModelText(t *testing.T) {
	call := gateway.ToolCall{ID: "original-tool-call", Type: "function"}
	call.Function.Name, call.Function.Arguments = "image_propose", `{"prompt":"must never execute"}`
	run := Run{Modality: "text", PersonalAgent: &PersonalAgentBindingV1{LoopPolicyVersion: 1}, Budget: Budget{MaxSteps: 6}}
	attempt := Attempt{OperationID: "original-step-0006", Step: 6, Result: gateway.Result{Text: "ORIGINAL_PROVIDER_RESPONSE", ToolCalls: []gateway.ToolCall{call}, InputTokens: 12, OutputTokens: 13}}
	if !rejectAgentFinalTools(run, &attempt) || attempt.Status != "failed" || attempt.Result.Text != "ORIGINAL_PROVIDER_RESPONSE" || attempt.Result.InputTokens != 12 || attempt.Result.OutputTokens != 13 || !reflect.DeepEqual(attempt.Result.ToolCalls, []gateway.ToolCall{call}) || attempt.Error.Code != "AGENT_FINALIZATION_INCOMPLETE" {
		t.Fatal("original reply or controlled stop was lost", attempt)
	}
	if len(attempt.Result.ToolMessages) != 1 || attempt.Result.ToolMessages[0].ToolCallID != call.ID || !strings.Contains(attempt.Result.ToolMessages[0].Content, `"outcome":"not_executed"`) || attemptStep(attempt).Outcome != "failed" {
		t.Fatal("no-execute receipt or original failure semantics lost", attempt)
	}
	for _, legacy := range []bool{false, true} {
		clean := Attempt{Step: 6, Result: gateway.Result{Text: "valid final reply"}}
		if legacy {
			run.PersonalAgent.LoopPolicyVersion = 0
			clean.Result.ToolCalls = []gateway.ToolCall{call}
		}
		before := string(marshal(clean))
		if rejectAgentFinalTools(run, &clean) || string(marshal(clean)) != before {
			t.Fatal("ordinary final answer or legacy result was rewritten", clean)
		}
	}
}

func TestAgentFinalizationRejectsMediaBeforeJSONCanEraseIt(t *testing.T) {
	for _, profile := range []string{"personal", "canvas"} {
		for _, refs := range []bool{false, true} {
			run := Run{Modality: "text", PersonalAgent: &PersonalAgentBindingV1{LoopPolicyVersion: 1}}
			if profile == "canvas" {
				run.PersonalAgent = nil
				run.CanvasAgent = &CanvasAgentBindingV1{LoopPolicyVersion: 1}
			}
			attempt := Attempt{Result: gateway.Result{Text: "original provider reply"}}
			if refs {
				attempt.Result.ArtifactRefs = []string{"unexpected-media"}
			} else {
				attempt.Result.Artifacts = []gateway.Artifact{{Name: "unexpected.png", Data: []byte("original synthetic bytes")}}
			}
			if !rejectAgentDirectArtifacts(run, &attempt) || attempt.Status != "failed" || attempt.Result.Text != "original provider reply" || attempt.Error.Certainty != "confirmed_failed" {
				t.Fatal("direct media became an accepted text-only projection", profile, refs, attempt)
			}
		}
	}
	before := []gateway.Message{{Role: "tool", ToolCallID: "first", Content: "original receipt"}}
	after := upsertAgentToolMessage(before, gateway.Message{Role: "tool", ToolCallID: "first", Content: "same original receipt"})
	if len(after) != 1 || after[0].Content != "same original receipt" || len(upsertAgentToolMessage(after, gateway.Message{Role: "tool", ToolCallID: "second"})) != 2 {
		t.Fatal("recovering a receipt duplicated its tool-call identity", after)
	}
}

func TestAgentFinalizationToolIdentityDistinguishesUnknownFromMalformed(t *testing.T) {
	run := Run{PersonalAgent: &PersonalAgentBindingV1{LoopPolicyVersion: 1}}
	valid := gateway.ToolCall{ID: "original-call", Type: "function"}
	valid.Function.Name = "unlisted_tool"
	for _, kind := range []string{"empty", "duplicate", "non-function", "unlisted"} {
		attempt := Attempt{Result: gateway.Result{Text: "original model response", ToolCalls: []gateway.ToolCall{valid}}}
		switch kind {
		case "empty":
			attempt.Result.ToolCalls[0].ID = " "
		case "duplicate":
			attempt.Result.ToolCalls = append(attempt.Result.ToolCalls, valid)
		case "non-function":
			attempt.Result.ToolCalls[0].Type = "unregistered-type"
		}
		rejected := rejectAgentToolCallShape(run, &attempt)
		if rejected != (kind != "unlisted") || attempt.Result.Text != "original model response" || rejected && (attempt.Status != "failed" || attempt.Error.Code != "AGENT_TOOL_CALL_INVALID") {
			t.Fatal("known denial and malformed response were conflated", kind, attempt)
		}
	}
}

func TestAgentFinalizationPGSixCallsFinalWireAndRecovery(t *testing.T) {
	for _, profile := range []string{"personal", "canvas"} {
		for _, illegal := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/illegal=%v", profile, illegal), func(t *testing.T) {
				a, _, principal, project, create := productionFixture(t)
				ctx := context.Background()
				var calls, sinks atomic.Int32
				provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					var wire map[string]json.RawMessage
					if err := json.NewDecoder(r.Body).Decode(&wire); err != nil {
						t.Error(err)
					}
					n := int(calls.Add(1))
					if n > 6 {
						t.Error("an unapproved seventh provider request was made")
					}
					if (n < 6) != (len(wire["tools"]) > 0) {
						t.Errorf("step=%d offered tools=%s", n, wire["tools"])
					}
					message := map[string]any{"role": "assistant", "content": "保留原答复"}
					if profile == "canvas" {
						message["content"] = `{"reply":"只报告实际读取的资料，未执行任何改稿。","proposal":null,"issues":[]}`
					}
					if n < 6 || illegal {
						call := gateway.ToolCall{ID: fmt.Sprintf("original-call-%d", n), Type: "function"}
						call.Function.Name, call.Function.Arguments = "project_list", `{"query":""}`
						if profile == "canvas" {
							call.Function.Name, call.Function.Arguments = "canvas_project_read", `{}`
						}
						message["tool_calls"] = []gateway.ToolCall{call}
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": message}}})
				}))
				defer provider.Close()
				a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL, Model: "synthetic-finalization", APIKey: "synthetic-only", AllowHTTP: true}, Client: provider.Client()}
				a.Sink = func(context.Context, Run, string, gateway.Artifact) (string, error) {
					sinks.Add(1)
					return "", fmt.Errorf("agent finalization must never reach artifact sink")
				}
				var run Run
				if profile == "personal" {
					_, run = personalTestTurn(t, a, principal, "核对目录后只讨论，不制作", "", "", "")
					if run.PersonalAgent.LoopPolicyVersion != 1 {
						t.Fatal("new personal admission did not opt into finalization")
					}
				} else {
					target := create("原节点不能被收尾修改")
					id := uuid.NewString()
					run = Run{ID: id, SessionID: id, CanvasAgent: &CanvasAgentBindingV1{SchemaVersion: 2, LoopPolicyVersion: 1, Mode: "general"}, Scope: Scope{WorkspaceID: principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: principal.UserID, ObjectIDs: []string{target}, AllowedTools: canvasToolNamesForVersion(2)}, Goal: "读取项目资料后只讨论当前节点", Modality: "text", Mode: "discuss", Budget: canvasAgentBudget(), TargetSnapshot: &TargetSnapshot{SchemaVersion: 1, EntityID: target, Revision: 1}}
					if err := a.Repo.Create(ctx, run); err != nil {
						t.Fatal(err)
					}
				}
				if _, err := a.Repo.Transition(ctx, run.ID, Running, ""); err != nil {
					t.Fatal(err)
				}
				for step := 1; step <= 6; step++ {
					result, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: step})
					want := "continue"
					if step == 6 {
						want = "completed"
						if illegal {
							want = "failed"
						}
					}
					if err != nil || result.Outcome != want {
						t.Fatalf("step=%d outcome=%s want=%s error=%v reason=%s", step, result.Outcome, want, err, result.Reason)
					}
					if step < 6 {
						// Temporal's public StepResult intentionally omits tool payloads.
						// Verify the durable original, without broadening that projection.
						original, err := a.Repo.Attempt(ctx, fmt.Sprintf("%s-step-%04d", run.ID, step))
						if err != nil || len(original.Result.ToolMessages) != 1 || strings.Contains(original.Result.ToolMessages[0].Content, `"outcome":"denied"`) {
							t.Fatalf("step=%d did not actually read its authorized project tool: %+v error=%v", step, original.Result.ToolMessages, err)
						}
					}
				}
				last, err := a.Repo.Attempt(ctx, run.ID+"-step-0006")
				if err != nil || len(last.Request.Tools) != 0 || last.Step != 6 || calls.Load() != 6 || sinks.Load() != 0 {
					t.Fatal("last original request or call budget changed", last, err, calls.Load(), sinks.Load())
				}
				if illegal && (last.Error == nil || last.Error.Code != "AGENT_FINALIZATION_INCOMPLETE" || len(last.Result.ToolMessages) != 1 || !strings.Contains(last.Result.ToolMessages[0].Content, "not_executed")) {
					t.Fatal("illegal final tool request was not retained as a local stop", last)
				}
				for replay := 0; replay < 2; replay++ {
					if _, err = a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 6}); err != nil {
						t.Fatal(err)
					}
				}
				if blocked, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 7}); err != nil || blocked.Outcome != "blocked" {
					t.Fatal("seventh step was not locally rejected", blocked, err)
				}
				var attempts, budgets int
				if err = a.Repo.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_attempts WHERE run_id=$1),(SELECT count(*) FROM runtime_budget WHERE run_id=$1)`, run.ID).Scan(&attempts, &budgets); err != nil || attempts != 6 || budgets != 6 || calls.Load() != 6 {
					t.Fatal("recovery created extra work", attempts, budgets, calls.Load(), err)
				}
			})
		}
	}
}

func TestAgentFinalizationPGMalformedCallStopsWithOriginalReply(t *testing.T) {
	for _, shape := range []string{"empty-id", "duplicate-id", "wrong-type"} {
		t.Run(shape, func(t *testing.T) {
			a, _, principal, _, _ := productionFixture(t)
			ctx := context.Background()
			var calls atomic.Int32
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				call := gateway.ToolCall{ID: "original-call", Type: "function"}
				call.Function.Name, call.Function.Arguments = "project_list", `{"query":""}`
				if shape == "empty-id" {
					call.ID = " "
				} else if shape == "wrong-type" {
					call.Type = "unregistered"
				}
				tools := []gateway.ToolCall{call}
				if shape == "duplicate-id" {
					tools = append(tools, call)
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": gateway.Message{Role: "assistant", Content: "original malformed reply", ToolCalls: tools}}}})
			}))
			defer provider.Close()
			a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL, Model: "synthetic-malformed-finalization", APIKey: "synthetic-only", AllowHTTP: true}, Client: provider.Client()}
			_, run := personalTestTurn(t, a, principal, "查询工程目录", "", "", "")
			if _, err := a.Repo.Transition(ctx, run.ID, Running, ""); err != nil {
				t.Fatal(err)
			}
			for replay := 0; replay < 2; replay++ {
				step, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
				if err != nil || step.Outcome != "failed" || calls.Load() != 1 {
					t.Fatal("malformed original reply retried or left unresolved", step, err, calls.Load())
				}
			}
			original, err := a.Repo.Attempt(ctx, run.ID+"-step-0001")
			var receipts int
			if countErr := a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_events WHERE run_id=$1 AND event_type='agent.tool.receipt'`, run.ID).Scan(&receipts); countErr != nil {
				t.Fatal(countErr)
			}
			if err != nil || original.Status != "failed" || original.Error == nil || original.Error.Code != "AGENT_TOOL_CALL_INVALID" || original.Result.Text != "original malformed reply" || len(original.Result.ToolCalls) == 0 || len(original.Result.ToolMessages) != 0 || receipts != 0 {
				t.Fatal("malformed reply lost its raw evidence or executed a tool", original, receipts, err)
			}
		})
	}
}
