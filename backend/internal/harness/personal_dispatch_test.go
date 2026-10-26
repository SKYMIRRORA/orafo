package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"orafo/internal/data"
	"orafo/internal/gateway"
)

func TestPersonalDispatchMaterialDoesNotInventMissingPins(t *testing.T) {
	run := Run{ID: uuid.NewString(), PersonalAgent: &PersonalAgentBindingV1{UseMemories: true}}
	memory := data.PersonalMemory{ID: uuid.NewString(), Revision: 3, Text: "synthetic private preference"}
	message := gateway.Message{Role: "tool", ToolCallID: "memory-original", Content: string(marshal(map[string]any{"memories": []data.PersonalMemory{memory}}))}
	render := PromptRender{Compiler: "orafo-personal-agent-v1", Messages: []gateway.Message{message}, PersonalMemorySources: map[string]int64{memory.ID: 3}}
	RefreshRenderHash(&render)
	attempt := Attempt{RunID: run.ID, OperationID: run.ID + "-step-0001", Step: 1, Request: gateway.Request{Messages: render.Messages}, Render: render}
	if err := validatePersonalDispatchMaterial(run, attempt); err != nil {
		t.Fatal("valid original pin was rejected", err)
	}
	for _, mutation := range []string{"missing-pin", "missing-render", "wrong-request", "changed-render"} {
		t.Run(mutation, func(t *testing.T) {
			changed := attempt
			switch mutation {
			case "missing-pin":
				changed.Render.PersonalMemorySources = nil
				RefreshRenderHash(&changed.Render)
			case "missing-render":
				changed.Render = PromptRender{}
			case "wrong-request":
				changed.Request.Messages = []gateway.Message{{Role: "user", Content: "replacement"}}
			case "changed-render":
				changed.Render.Compiler = "untrusted"
			}
			if err := validatePersonalDispatchMaterial(run, changed); err == nil || !strings.Contains(err.Error(), "PERSONAL_CONTEXT_UNPROVABLE") {
				t.Fatal("missing provenance was invented or ignored", err)
			}
		})
	}
}

func TestPersonalDispatchPGRechecksSourcesAfterMeterWait(t *testing.T) {
	for _, mutation := range []string{"delete-memory", "legacy-delete-memory", "disable-memory", "revoke-membership", "cancel", "profile-edit", "unrelated-memory", "profile-during-provider"} {
		t.Run(mutation, func(t *testing.T) {
			a, store, principal, _, _ := productionFixture(t)
			ctx := context.Background()
			memory, err := store.CreatePersonalMemory(ctx, principal, data.CreatePersonalMemory{ID: uuid.NewString(), MessageID: uuid.NewString(), Text: "紫色自然光"})
			if err != nil {
				t.Fatal(err)
			}
			var calls atomic.Int32
			lateProfileWrite := make(chan error, 1)
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
				n := calls.Add(1)
				message := map[string]any{"role": "assistant", "content": "依据原读取答复"}
				if n == 1 {
					call := gateway.ToolCall{ID: "actual-memory-read", Type: "function"}
					call.Function.Name, call.Function.Arguments = "personal_memory_search", `{"query":"紫色"}`
					message["tool_calls"] = []gateway.ToolCall{call}
				}
				if n == 2 && mutation == "profile-during-provider" {
					writeCtx, cancel := context.WithTimeout(request.Context(), 2*time.Second)
					defer cancel()
					_, err := store.SavePersonalProfile(writeCtx, principal, data.PatchPersonalProfile{MessageID: uuid.NewString(), ExpectedRevision: 0, Name: "发送期间改名", Instructions: "保持原记忆"})
					lateProfileWrite <- err
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": message}}})
			}))
			defer provider.Close()
			a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL, Model: "MiniMax-M3", APIKey: "synthetic-only", AllowHTTP: true}, Client: provider.Client()}
			_, run := personalTestTurn(t, a, principal, "查询我的紫色偏好后讨论", "", "", "")
			if mutation == "legacy-delete-memory" {
				legacyTools := []string{"project_list", "current_project_read", "current_runs_read", "image_propose", "personal_memory_search"}
				if _, err = store.Pool.Exec(ctx, `UPDATE runtime_runs SET data=jsonb_set(jsonb_set(data,'{personalAgent,loopPolicyVersion}','0'::jsonb),'{scope,allowedTools}',$2::jsonb) WHERE id=$1`, run.ID, marshal(legacyTools)); err != nil {
					t.Fatal(err)
				}
			}
			if _, err = a.Repo.Transition(ctx, run.ID, Running, ""); err != nil {
				t.Fatal(err)
			}
			if first, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1}); err != nil || first.Outcome != "continue" || calls.Load() != 1 {
				t.Fatal("actual source tool call failed", first, err, calls.Load())
			}
			var originalRequest, originalRender []byte
			meter := &referenceDispatchMeter{wait: func(ctx context.Context, workspace, operation string) error {
				var status string
				if err := store.Pool.QueryRow(ctx, `SELECT status,request,render FROM runtime_attempts WHERE operation_id=$1`, operation).Scan(&status, &originalRequest, &originalRender); err != nil || status != "dispatching" {
					t.Fatal("source mutation did not occur after original preparation", status, err)
				}
				switch mutation {
				case "delete-memory", "legacy-delete-memory":
					_, err := store.DeletePersonalMemory(ctx, principal, memory.ID, data.DeletePersonalMemory{MessageID: uuid.NewString(), ExpectedRevision: memory.Revision})
					return err
				case "disable-memory":
					_, err := store.Pool.Exec(ctx, `UPDATE personal_agent_memories SET status='inactive',revision=revision+1 WHERE id=$1`, memory.ID)
					return err
				case "revoke-membership":
					_, err := store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, principal.WorkspaceID, principal.UserID)
					return err
				case "cancel":
					_, err := store.Pool.Exec(ctx, `UPDATE runtime_runs SET control='cancel' WHERE id=$1`, run.ID)
					return err
				case "profile-edit":
					_, err := store.SavePersonalProfile(ctx, principal, data.PatchPersonalProfile{MessageID: uuid.NewString(), ExpectedRevision: 0, Name: "新名字", Instructions: "用自然中文"})
					return err
				case "unrelated-memory":
					_, err := store.CreatePersonalMemory(ctx, principal, data.CreatePersonalMemory{ID: uuid.NewString(), MessageID: uuid.NewString(), Text: "新增的无关偏好"})
					return err
				}
				return nil
			}}
			a.Meter = meter
			step, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 2})
			allowed := mutation == "profile-edit" || mutation == "unrelated-memory" || mutation == "profile-during-provider"
			want, count := "failed", int32(1)
			if allowed {
				want, count = "completed", 2
			}
			if err != nil || step.Outcome != want || calls.Load() != count {
				t.Fatal("post-meter source decision wrong", step, err, calls.Load(), want)
			}
			if mutation == "profile-during-provider" {
				select {
				case err := <-lateProfileWrite:
					if err != nil {
						t.Fatal("dispatch held a SQL/advisory lock across provider I/O", err)
					}
				default:
					t.Fatal("provider did not exercise a concurrent authoring transaction")
				}
			}
			settled, err := a.Repo.Attempt(ctx, run.ID+"-step-0002")
			var savedRequest gateway.Request
			var savedRender PromptRender
			if json.Unmarshal(originalRequest, &savedRequest) != nil || json.Unmarshal(originalRender, &savedRender) != nil || err != nil || string(marshal(settled.Request)) != string(marshal(savedRequest)) || string(marshal(settled.Render)) != string(marshal(savedRender)) {
				t.Fatal("the original prepared request/render was replaced", err)
			}
			if !allowed && (settled.Error == nil || settled.Error.Certainty != "not_dispatched" || settled.Result.Outcome != "not_dispatched" || meter.finishes[0].outcome != "released") {
				t.Fatal("rejected original was not settled as known no-send", settled, meter)
			}
			if !allowed && mutation != "revoke-membership" && mutation != "cancel" {
				if _, err = a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 2}); err != nil || calls.Load() != count || len(meter.admits) != 1 || len(meter.reserves) != 1 {
					t.Fatal("recovery re-dispatched rejected original", err, calls.Load())
				}
			}
		})
	}
}

func TestPersonalDispatchMaterialChecksTransitiveHistoryReports(t *testing.T) {
	run := Run{ID: uuid.NewString(), PersonalAgent: &PersonalAgentBindingV1{UseMemories: true}}
	reportID, digest := uuid.NewString(), strings.Repeat("a", 64)
	message := gateway.Message{Role: "tool", ToolCallID: "original-history-read", Content: string(marshal(map[string]any{"kind": personalHistoryToolKind, "sandboxReports": map[string]string{reportID: digest}}))}
	render := PromptRender{Compiler: "orafo-personal-agent-v1", Messages: []gateway.Message{message}, PersonalSandboxReports: map[string]string{reportID: digest}}
	RefreshRenderHash(&render)
	attempt := Attempt{RunID: run.ID, OperationID: run.ID + "-step-0001", Step: 1, Request: gateway.Request{Messages: render.Messages}, Render: render}
	if err := validatePersonalDispatchMaterial(run, attempt); err != nil {
		t.Fatal("valid inherited report pin was rejected", err)
	}
	for _, pins := range []map[string]string{nil, {reportID: strings.Repeat("b", 64)}} {
		changed := attempt
		changed.Render.PersonalSandboxReports = pins
		RefreshRenderHash(&changed.Render)
		if err := validatePersonalDispatchMaterial(run, changed); err == nil || !strings.Contains(err.Error(), "PERSONAL_CONTEXT_UNPROVABLE") {
			t.Fatal("transitive historical report omitted or substituted its original digest", err)
		}
	}
}

func TestPersonalDispatchPGReportRevokedWhileMeterWaits(t *testing.T) {
	a, inspection, input, scope := sandboxDBFixture(t)
	ctx := context.Background()
	principal := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID, Role: "owner"}
	_, parent := personalTestTurn(t, a, principal, "检查当前项目素材的技术信息", input.ProjectID, input.BranchID, "")
	parent, err := a.Repo.Transition(ctx, parent.ID, Running, "")
	if err != nil {
		t.Fatal(err)
	}
	inspect := gateway.ToolCall{ID: "original-inspect", Type: "function"}
	inspect.Function.Name, inspect.Function.Arguments = "sandbox_inspect", string(marshal(map[string]any{"assetIds": input.AssetIDs}))
	accepted, err := a.executePersonalTool(ctx, parent, inspect)
	if err != nil {
		t.Fatal(err)
	}
	var admission struct {
		RunID string `json:"runId"`
	}
	if json.Unmarshal([]byte(accepted.Content), &admission) != nil || admission.RunID == "" {
		t.Fatal("actual inspection identity missing", accepted)
	}
	if _, err = a.Repo.Transition(ctx, admission.RunID, Running, ""); err != nil {
		t.Fatal(err)
	}
	if result, err := a.SandboxStep(ctx, admission.RunID); err != nil || result.Outcome != "completed" {
		t.Fatal("fixture inspection failed", result, err)
	}
	if _, err = a.Repo.Transition(ctx, admission.RunID, Succeeded, ""); err != nil {
		t.Fatal(err)
	}
	read := gateway.ToolCall{ID: "original-report-read", Type: "function"}
	read.Function.Name, read.Function.Arguments = "sandbox_report_read", string(marshal(map[string]any{"runId": admission.RunID}))
	report, err := a.executePersonalTool(ctx, parent, read)
	if err != nil || !strings.Contains(report.Content, `"ready":true`) {
		t.Fatal("actual ready report missing", report, err)
	}
	first := gateway.Result{ToolCalls: []gateway.ToolCall{read}, ToolMessages: []gateway.Message{report}}
	originalRender, err := a.Repo.compilePersonal(ctx, parent)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.Repo.Pool.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render,result) VALUES($1,$2,1,'succeeded','{}',$3,$4)`, parent.ID+"-step-0001", parent.ID, marshal(originalRender), marshal(first)); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer provider.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL, Model: "MiniMax-M3", APIKey: "synthetic-only", AllowHTTP: true}, Client: provider.Client()}
	meter := &referenceDispatchMeter{wait: func(ctx context.Context, _, operation string) error {
		var rendered []byte
		if err := a.Repo.Pool.QueryRow(ctx, `SELECT render FROM runtime_attempts WHERE operation_id=$1 AND status='dispatching'`, operation).Scan(&rendered); err != nil {
			return err
		}
		var saved PromptRender
		if json.Unmarshal(rendered, &saved) != nil || saved.PersonalSandboxReports[admission.RunID] == "" {
			t.Fatal("original report pin absent before waiting")
		}
		_, err := a.Repo.Pool.Exec(ctx, `UPDATE asset_use_records SET revision=revision+1 WHERE asset_id=$1`, input.AssetIDs[0])
		return err
	}}
	a.Meter = meter
	step, err := a.ExecuteStep(ctx, StepInput{RunID: parent.ID, Step: 2})
	if err != nil || step.Outcome != "failed" || calls.Load() != 0 || inspection.starts != 1 {
		t.Fatal("revoked report crossed the final send gate", step, err, calls.Load(), inspection.starts)
	}
	original, err := a.Repo.Attempt(ctx, parent.ID+"-step-0002")
	if err != nil || original.Error == nil || original.Error.Code != "SANDBOX_SOURCE_REVOKED" || original.Error.Certainty != "not_dispatched" || len(meter.finishes) != 1 || meter.finishes[0].outcome != "released" {
		t.Fatal("report denial did not retain original no-send/accounting", original, err, meter)
	}
}
