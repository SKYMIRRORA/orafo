package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/gateway"
)

func TestCreationSkillEmptyToolScopeDoesNotFallback(t *testing.T) {
	for _, scope := range []Scope{{}, {AllowedTools: []string{}}} {
		if len(ToolSchemas(scope)) != 0 {
			t.Fatal("empty tool authority gained default schemas")
		}
	}
	ordinary := ToolSchemas(Scope{AllowedTools: []string{"memory.search", "skill.load"}})
	if len(ordinary) != 2 {
		t.Fatal("ordinary text read tools were changed")
	}
}

func TestPostgresCreationSkillToolFreeSingleStepActualWireAndLegacyScope(t *testing.T) {
	a, store, principal, project, create := productionFixture(t)
	ctx := context.Background()
	const proposal = `{"schemaVersion":1,"skillId":"script-rewrite","reply":"压缩重复信息，原事实保持。","issues":[],"replacements":[{"before":"我一直在等你回来拿鞋。","after":"总算记起来了。"}]}`
	var bodies []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		bodies = append(bodies, body)
		json.NewEncoder(w).Encode(map[string]any{"id": "offline-creation-skill-text", "choices": []any{map[string]any{"message": map[string]any{"content": proposal}, "finish_reason": "stop"}}})
	}))
	defer server.Close()
	g := &gateway.Gateway{Text: gateway.Channel{Endpoint: server.URL, Model: "MiniMax-M3", APIKey: "offline-fixture-only", AllowHTTP: true}, Client: server.Client(), TextThinking: "adaptive"}
	a.Gateway = g
	svc := NewService(store.Pool, nil, g)
	svc.Repo = a.Repo
	svc.SetAuthorize(func(*http.Request) (string, string, error) { return principal.WorkspaceID, principal.UserID, nil })
	svc.SetProjectAccess(a.Authorize)
	for _, mode := range []string{"new creation", "persisted legacy creation defaults", "ordinary text"} {
		t.Run(mode, func(t *testing.T) {
			id, target := uuid.NewString(), create("师傅：“我一直在等你回来拿鞋。”")
			goal := CreationSkillGoalMarker + "\n只打磨上述原句，严格返回JSON候选，不调用工具。"
			if mode == "ordinary text" {
				goal = "普通文字任务沿用原有只读工具。"
			}
			request := CreateRunRequest{ID: id, SessionID: id, ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, Goal: goal, Modality: "text", Mode: "delegate", Budget: Budget{MaxSteps: 1, MaxOutputTokens: 8192, MaxDurationSeconds: 900}}
			response := httptest.NewRecorder()
			svc.Handler().ServeHTTP(response, httptest.NewRequest("POST", "/runs", bytes.NewReader(marshal(request))))
			if response.Code != http.StatusAccepted {
				t.Fatal("real HTTP admission refused the bounded request", response.Code, response.Body.String())
			}
			stored, err := a.Repo.Get(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "ordinary text" {
				if len(stored.Scope.AllowedTools) != 2 {
					t.Fatal("ordinary text admission lost its original tools")
				}
			} else if stored.Scope.AllowedTools != nil {
				t.Fatal("new creation admission retained ordinary tool authority")
			}
			if mode == "persisted legacy creation defaults" {
				// This affects only the isolated fixture, never the actual paid
				// first Run. The activity must suppress its old schema defaults
				// without rewriting that persisted metadata.
				if _, err = store.Pool.Exec(ctx, `UPDATE runtime_runs SET data=jsonb_set(data,'{scope,allowedTools}','["memory.search","skill.load"]'::jsonb) WHERE id=$1`, id); err != nil {
					t.Fatal(err)
				}
			}
			if _, err = a.Repo.Transition(ctx, id, Running, "isolated one-step execution"); err != nil {
				t.Fatal(err)
			}
			before := len(bodies)
			result, err := a.ExecuteStep(ctx, StepInput{RunID: id, Step: 1})
			if err != nil || result.Outcome != "completed" || result.Result.Text != "" || len(bodies) != before+1 {
				t.Fatal("single step did not complete the JSON candidate", result.Outcome, err)
			}
			body := bodies[len(bodies)-1]
			thinking, ok := body["thinking"].(map[string]any)
			if !ok || g.TextThinking != "adaptive" {
				t.Fatal("per-attempt control changed or lost the inherited text setting")
			}
			if mode == "ordinary text" {
				wire := string(marshal(body["tools"]))
				if !strings.Contains(wire, "memory_search") || !strings.Contains(wire, "skill_load") || thinking["type"] != "adaptive" {
					t.Fatal("ordinary text wire lost its original tools or thinking default")
				}
			} else if _, exists := body["tools"]; exists {
				t.Fatal("creation wire still advertised tools", body["tools"])
			} else if thinking["type"] != "disabled" {
				t.Fatal("creation request did not explicitly disable supported M3 thinking")
			}
			if _, exists := body["tool_choice"]; exists {
				t.Fatal("a new gateway tool-choice default was introduced")
			}
			attempt, err := a.Repo.Attempt(ctx, id+"-step-0001")
			if err != nil || attempt.Status != "succeeded" || attempt.Result.Text != proposal || len(attempt.Result.ToolCalls) != 0 || len(attempt.Result.ToolMessages) != 0 {
				t.Fatal("tool-free candidate was not durably settled", err)
			}
			if mode != "ordinary text" && len(attempt.Request.Tools) != 0 {
				t.Fatal("frozen attempt restored tool schemas")
			}
			if mode != "ordinary text" && (attempt.Request.Text == nil || attempt.Request.Text.Thinking != "disabled") {
				t.Fatal("the provider control was not frozen in the original attempt")
			}
			if mode == "ordinary text" && attempt.Request.Text != nil {
				t.Fatal("ordinary text unexpectedly gained a per-attempt override")
			}
			if _, err = a.ExecuteStep(ctx, StepInput{RunID: id, Step: 1}); err != nil || len(bodies) != before+1 {
				t.Fatal("settled single step was sent again", err)
			}
			if _, err = a.Repo.Transition(ctx, id, Succeeded, "one-step candidate complete"); err != nil {
				t.Fatal(err)
			}
			after, err := a.Repo.Get(ctx, id)
			if err != nil || after.State != Succeeded || after.Goal != request.Goal || after.Budget != request.Budget || after.Result.Text != proposal {
				t.Fatal("completion changed the original request or lost JSON", err)
			}
			if after.Text != nil {
				t.Fatal("execution rewrote stored Run controls")
			}
			var candidates int
			if err = store.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE entity_id=$1 AND NOT selected`, target).Scan(&candidates); err != nil || candidates != 1 {
				t.Fatal("one-step completion did not preserve exactly one unadopted candidate", candidates, err)
			}
			if mode != "ordinary text" {
				var retrievals int
				if err = store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_memory_retrievals WHERE run_id=$1`, id).Scan(&retrievals); err != nil || retrievals != 0 || attempt.Render.MemoryRetrieval != nil {
					t.Fatal("creation skill retrieved an unfrozen project memory", retrievals, err)
				}
			}
			if mode == "persisted legacy creation defaults" && len(after.Scope.AllowedTools) != 2 {
				t.Fatal("legacy stored tool metadata was rewritten")
			}
		})
	}
}

func TestPostgresCreationSkillUnsolicitedProviderToolsFailWithoutExecutingReadTools(t *testing.T) {
	a, store, principal, project, create := productionFixture(t)
	ctx := context.Background()
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if _, exists := body["tools"]; exists {
			t.Error("unexpected tool schemas on the creation request")
			http.Error(w, "unexpected tools", http.StatusBadRequest)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"id": "offline-unsolicited-tool", "choices": []any{map[string]any{"message": map[string]any{"tool_calls": []any{map[string]any{"id": "unsolicited-read", "type": "function", "function": map[string]any{"name": "memory_search", "arguments": `{"query":"must not execute"}`}}}}, "finish_reason": "tool_calls"}}})
	}))
	defer server.Close()
	g := &gateway.Gateway{Text: gateway.Channel{Endpoint: server.URL, Model: "MiniMax-M3", APIKey: "offline-fixture-only", AllowHTTP: true}, Client: server.Client()}
	a.Gateway = g
	svc := NewService(store.Pool, nil, g)
	svc.Repo = a.Repo
	svc.SetAuthorize(func(*http.Request) (string, string, error) { return principal.WorkspaceID, principal.UserID, nil })
	svc.SetProjectAccess(a.Authorize)
	id := uuid.NewString()
	request := CreateRunRequest{ID: id, SessionID: id, ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: create("原正文保持"), Goal: CreationSkillGoalMarker + "\n返回待审文字候选。", Modality: "text", Mode: "delegate", Budget: Budget{MaxSteps: 1, MaxOutputTokens: 8192, MaxDurationSeconds: 900}}
	w := httptest.NewRecorder()
	svc.Handler().ServeHTTP(w, httptest.NewRequest("POST", "/runs", bytes.NewReader(marshal(request))))
	if w.Code != http.StatusAccepted {
		t.Fatal(w.Code, w.Body.String())
	}
	if _, err := a.Repo.Transition(ctx, id, Running, "isolated unsolicited tool response"); err != nil {
		t.Fatal(err)
	}
	result, err := a.ExecuteStep(ctx, StepInput{RunID: id, Step: 1})
	if err != nil || result.Outcome != "failed" || !strings.Contains(result.Reason, "CREATION_SKILL_TOOL_DENIED") || calls != 1 {
		t.Fatal("unsolicited tool response did not fail closed", result.Outcome, err)
	}
	attempt, err := a.Repo.Attempt(ctx, id+"-step-0001")
	if err != nil || attempt.Status != "failed" || len(attempt.Result.ToolCalls) != 1 || len(attempt.Result.ToolMessages) != 0 {
		t.Fatal("unexpected tool was executed or its original evidence lost", err)
	}
	var takes int
	if err = store.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE entity_id=$1`, request.TargetObjectID).Scan(&takes); err != nil || takes != 0 {
		t.Fatal("unexpected tool response created a candidate", takes, err)
	}
}
