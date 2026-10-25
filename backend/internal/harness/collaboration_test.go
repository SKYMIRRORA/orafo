package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/gateway"
	"orafo/internal/sandbox"
)

func collaborationTestRequest() CollaborationRequest {
	return CollaborationRequest{CommandID: uuid.NewString(), ProjectID: uuid.NewString(), BranchID: uuid.NewString(), TargetObjectID: uuid.NewString(), ExpectedObjectRevision: 1, Goal: "根据固定来源核对两个数值，明确证据缺口", URLs: []string{"https://example.com/"}, Python: CollaborationPython{AssetIDs: []string{uuid.NewString()}, Code: "import json\nopen('/output/result.json','w').write(json.dumps({'count':2}))\n", Outputs: []sandbox.PythonOutputSpec{{Slot: "result-json", MediaType: "application/json"}}}, Limits: CollaborationLimits{MaxConcurrent: 1, MaxModelCalls: 12, MaxTotalTokens: 1 << 20, MaxOutputTokensPerCall: 512, MaxStepsPerRole: 4, MaxContextBytes: 65536, MaxToolCallsPerRole: 8, MaxDurationSeconds: 600}}
}
func TestCollaborationRequestRejectsUnboundedAuthority(t *testing.T) {
	in := collaborationTestRequest()
	if e := in.validate(); e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		name   string
		change func(*CollaborationRequest)
	}{
		{"no-goal", func(v *CollaborationRequest) { v.Goal = "" }},
		{"bad-scope", func(v *CollaborationRequest) { v.BranchID = "other" }},
		{"http", func(v *CollaborationRequest) { v.URLs = []string{"http://example.com/"} }},
		{"query", func(v *CollaborationRequest) { v.URLs = []string{"https://example.com/?secret=x"} }},
		{"concurrency", func(v *CollaborationRequest) { v.Limits.MaxConcurrent = 4 }},
		{"unbounded-calls", func(v *CollaborationRequest) { v.Limits.MaxModelCalls = 49 }},
		{"unbounded-tokens", func(v *CollaborationRequest) { v.Limits.MaxTotalTokens = 8 << 20 }},
		{"unbounded-tools", func(v *CollaborationRequest) { v.Limits.MaxToolCallsPerRole = 17 }},
		{"unbounded-duration", func(v *CollaborationRequest) { v.Limits.MaxDurationSeconds = 3601 }},
		{"missing-code", func(v *CollaborationRequest) { v.Python.Code = "" }},
		{"missing-output", func(v *CollaborationRequest) { v.Python.Outputs = nil }},
		{"checkpoint-pair", func(v *CollaborationRequest) { v.CheckpointID = uuid.NewString() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var copy CollaborationRequest
			json.Unmarshal(marshal(in), &copy)
			tc.change(&copy)
			if copy.validate() == nil {
				t.Fatal("unsafe intent accepted")
			}
		})
	}
}
func TestCollaborationQuoteAndCanonicalContext(t *testing.T) {
	in := collaborationTestRequest()
	q, e := collaborationQuote("MiniMax-M3", in.Limits)
	if e != nil || q.MaxCredits < 1 || q.MaxCredits != q.CreditsPerCall*12 {
		t.Fatal(q, e)
	}
	if _, e = collaborationQuote("unpriced-model", in.Limits); e == nil {
		t.Fatal("unpriced model admitted")
	}
	if collaborationHash(json.RawMessage(`{"b":2,"a":1}`)) != collaborationHash(json.RawMessage(`{"a":1,"b":2}`)) {
		t.Fatal("jsonb key order changed digest")
	}
	next := in.Limits
	next.MaxModelCalls++
	q2, _ := collaborationQuote("MiniMax-M3", next)
	if q.Digest == q2.Digest {
		t.Fatal("quote ceiling change not bound")
	}
}
func TestCollaborationRolePermissionsAndExactApprovedArguments(t *testing.T) {
	in := collaborationTestRequest()
	for _, role := range CollaborationRoles() {
		tools := collaborationRoleTools(role.ID, true)
		scope := Scope{AllowedTools: tools}
		schemas := collaborationSchemas(scope)
		if len(schemas) != len(tools) {
			t.Fatal("tools diverge")
		}
		if role.ID != "analyst" && scope.AllowsTool("python.execute.approved") {
			t.Fatal("python permission widened")
		}
		if role.ID != "researcher" && scope.AllowsTool("web.read") {
			t.Fatal("web permission widened")
		}
	}
	for _, args := range []string{`{"url":"https://evil.example/"}`, `{"index":0,"code":"evil"}`, `{"index":-1}`, `{"index":1}`, `{"index":0.5}`, `null`} {
		if _, e := collaborationToolArguments("web.read", args, in); e == nil {
			t.Fatal("arbitrary URL/args accepted", args)
		}
	}
	if _, e := collaborationToolArguments("web.read", `{"index":0}`, in); e != nil {
		t.Fatal(e)
	}
	if _, e := collaborationToolArguments("python.execute.approved", `{"code":"print('evil')"}`, in); e == nil {
		t.Fatal("model rewrote program")
	}
	a := collaborationChildID("role-run", 0, "0", "web.read")
	if a != collaborationChildID("role-run", 0, "0", "web.read") || a == collaborationChildID("other-role-run", 0, "0", "web.read") {
		t.Fatal("logical child identity not stable/scoped")
	}
}
func TestCollaborationActualEvidenceAndLocalReworkClosure(t *testing.T) {
	in := collaborationTestRequest()
	c := CollaborationContext{RoleID: "researcher", InputDigest: "digest", Prepared: CollaborationPrepared{Request: in}}
	result := CollaborationResult{RoleID: c.RoleID, InputDigest: c.InputDigest, Summary: "fixture conclusion", Findings: []string{"fixture evidence"}, ReceiptIDs: []string{"context", "web"}, Verdict: "candidate"}
	receipts := []CollaborationReceipt{{CallID: "context", Name: "collaboration.context.read", State: "succeeded"}, {CallID: "web", Name: "web.read", State: "succeeded", ChildRunID: "web-original"}}
	if e := validateCollaborationResult(c, result, receipts); e != nil {
		t.Fatal(e)
	}
	if e := validateCollaborationResult(c, result, nil); e == nil {
		t.Fatal("manifest mistaken for actual read")
	}
	receipts[1].State = "claimed"
	if e := validateCollaborationResult(c, result, receipts); e == nil {
		t.Fatal("pending evidence accepted")
	}
	receipts[1].State = "succeeded"
	result.ReceiptIDs = append(result.ReceiptIDs, "forged")
	if e := validateCollaborationResult(c, result, receipts); e == nil {
		t.Fatal("invented evidence accepted")
	}
	tasks := []ProductionTask{{ID: "research", Spec: ProductionTaskSpec{LocalID: "researcher"}}, {ID: "analysis", Spec: ProductionTaskSpec{LocalID: "analyst", DependsOn: []string{"researcher"}}}, {ID: "review", Spec: ProductionTaskSpec{LocalID: "reviewer", DependsOn: []string{"researcher", "analyst"}}}, {ID: "unrelated", Spec: ProductionTaskSpec{LocalID: "unrelated"}}}
	affected, e := collaborationAffected(tasks, []string{"analysis"})
	if e != nil || len(affected) != 2 || !affected["review"] || affected["research"] || affected["unrelated"] {
		t.Fatal(affected, e)
	}
	if _, e = collaborationAffected(tasks, []string{"foreign"}); e == nil {
		t.Fatal("crossplan rework accepted")
	}
}

// All provider requests below terminate at this local protocol fixture. It
// tests independent calls and actual reply forwarding, not paid model quality.
func TestCollaborationPGThreeIndependentGatewayLoopsReworkAndBudget(t *testing.T) {
	a, _, media, scope := sandboxDBFixture(t)
	ctx := context.Background()
	target := uuid.NewString()
	if _, e := a.Repo.Pool.Exec(ctx, `INSERT INTO creative_entities(id,workspace_id,project_id,branch_id,type,title,content) VALUES($1,$2,$3,$4,'note','fixture source','frozen exact source: count=2')`, target, scope.WorkspaceID, scope.ProjectID, scope.BranchID); e != nil {
		t.Fatal(e)
	}
	var calls atomic.Int32
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var wire struct {
			Messages []gateway.Message `json:"messages"`
			Tools    []any             `json:"tools"`
		}
		if e := json.NewDecoder(r.Body).Decode(&wire); e != nil {
			t.Error(e)
			http.Error(w, "bad fixture request", 400)
			return
		}
		calls.Add(1)
		var manifest struct {
			RoleID      string `json:"roleId"`
			InputDigest string `json:"inputDigest"`
		}
		if e := json.Unmarshal([]byte(wire.Messages[1].Content), &manifest); e != nil {
			t.Error(e)
		}
		ids := []string{}
		for _, m := range wire.Messages {
			if m.Role == "tool" {
				ids = append(ids, m.ToolCallID)
			}
		}
		if len(ids) == 0 {
			names := []string{"collaboration_context_read"}
			if manifest.RoleID == "researcher" {
				names = append(names, "web_read")
			} else {
				names = append(names, "collaboration_candidate_read")
				if manifest.RoleID == "analyst" {
					names = append(names, "python_execute_approved")
				}
			}
			toolcalls := []any{}
			for i, name := range names {
				args := "{}"
				if name == "web_read" {
					args = `{"index":0}`
				}
				toolcalls = append(toolcalls, map[string]any{"id": fmt.Sprintf("%s-read-%d", manifest.RoleID, i), "type": "function", "function": map[string]any{"name": name, "arguments": args}})
			}
			json.NewEncoder(w).Encode(map[string]any{"id": "explicit-local-fixture-tools", "choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": "", "tool_calls": toolcalls}, "finish_reason": "tool_calls"}}, "usage": map[string]int{"prompt_tokens": 120, "completion_tokens": 30}})
			return
		}
		joined := string(marshal(wire.Messages))
		if !strings.Contains(joined, "frozen exact source") {
			t.Error("source was not actually read")
		}
		if manifest.RoleID == "analyst" && (!strings.Contains(joined, "actual public fixture result") || !strings.Contains(joined, "actual fixed python result")) {
			t.Error("actual researcher or python data not sent to analyst")
		}
		if manifest.RoleID == "reviewer" && (!strings.Contains(joined, "actual fixed python result") || !strings.Contains(joined, "analyst conclusion")) {
			t.Error("actual analysis evidence not sent to independent reviewer")
		}
		verdict := "candidate"
		if manifest.RoleID == "reviewer" {
			verdict = "pass"
		}
		result := CollaborationResult{RoleID: manifest.RoleID, InputDigest: manifest.InputDigest, Summary: manifest.RoleID + " conclusion (explicit local fixture)", Findings: []string{"actual receipt supports bounded fixture calculation"}, ReceiptIDs: ids, Verdict: verdict}
		json.NewEncoder(w).Encode(map[string]any{"id": "explicit-local-fixture-final", "choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": string(marshal(result))}, "finish_reason": "stop"}}, "usage": map[string]int{"prompt_tokens": 150, "completion_tokens": 50}})
	}))
	defer fixture.Close()
	t.Setenv("ORAFO_TEXT_ENDPOINT", fixture.URL)
	t.Setenv("ORAFO_TEXT_MODEL", "MiniMax-M3")
	t.Setenv("ORAFO_TEXT_API_KEY", "explicit-local-fixture-zero-real-cost")
	t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", "true")
	a.Gateway = gateway.FromEnv()
	_, config, e := a.Gateway.MethodConfiguration("text.generate")
	if e != nil {
		t.Fatal(e)
	}
	executed := map[string]int{}
	transientInjected := false
	a.CollaborationTools = &CollaborationToolExecutor{Execute: func(_ context.Context, _ Scope, intent CollaborationToolIntent) (json.RawMessage, error) {
		executed[intent.ChildRunID]++
		if intent.Name == "web.read" {
			if !transientInjected {
				transientInjected = true
				return nil, fmt.Errorf("explicit original child GET transient fixture failure")
			}
			return marshal(map[string]any{"status": "succeeded", "text": "actual public fixture result", "url": intent.URL}), nil
		}
		if intent.Name == "python.execute.approved" {
			if intent.Python.Code == "" {
				t.Error("approved code missing")
			}
			return marshal(map[string]any{"status": "succeeded", "text": "actual fixed python result", "count": 2}), nil
		}
		return nil, fmt.Errorf("unknown fixture tool")
	}}
	request := collaborationTestRequest()
	request.ProjectID, request.BranchID, request.TargetObjectID = scope.ProjectID, scope.BranchID, target
	request.Python.AssetIDs = media.AssetIDs
	request.Limits.MaxModelCalls = 12
	prepared, e := a.Repo.PrepareCollaboration(ctx, scope, request, "MiniMax-M3", config, nil)
	if e != nil {
		t.Fatal(e)
	}
	admit := CollaborationAdmission{CommandID: uuid.NewString(), PrepareCommandID: prepared.CommandID, ExpectedInputDigest: prepared.InputDigest, ExpectedQuoteDigest: prepared.Quote.Digest, ApproveMaxCredits: prepared.Quote.MaxCredits}
	bad := admit
	bad.ApproveMaxCredits--
	if _, e = a.Repo.AdmitCollaboration(ctx, scope, bad, "MiniMax-M3", config); e == nil {
		t.Fatal("missing monetary ceiling approval accepted")
	}
	plan, e := a.Repo.AdmitCollaboration(ctx, scope, admit, "MiniMax-M3", config)
	if e != nil {
		t.Fatal(e)
	}
	replayed, e := a.Repo.AdmitCollaboration(ctx, scope, admit, "MiniMax-M3", config)
	if e != nil || replayed.ID != plan.ID || replayed.RunID != plan.RunID {
		t.Fatal("admission replay changed original plan", e)
	}
	drive := func(want int) {
		t.Helper()
		for index := 0; index < want; index++ {
			tick, err := a.ProductionReconcile(ctx, ProductionTickInput{PlanID: plan.ID})
			if err != nil || len(tick.Dispatch) != 1 {
				t.Fatalf("dispatch=%+v err=%v", tick, err)
			}
			dispatch := tick.Dispatch[0]
			if _, err = a.Repo.Transition(ctx, dispatch.RunID, Running, ""); err != nil {
				t.Fatal(err)
			}
			for step := 1; step <= 2; step++ {
				out, err := a.ExecuteStep(ctx, StepInput{RunID: dispatch.RunID, Step: step})
				if err == nil && out.Outcome == "requires_input" && strings.Contains(out.Reason, "COLLABORATION_TOOL_PENDING") {
					before := calls.Load()
					a.SpoolRoot = t.TempDir()
					out, err = a.ExecuteStep(ctx, StepInput{RunID: dispatch.RunID, Step: step})
					if calls.Load() != before {
						t.Fatal("transient original tool recovery generated another model reply")
					}
				}
				if err != nil {
					t.Fatal(err)
				}
				expected := "continue"
				if step == 2 {
					expected = "completed"
				}
				if out.Outcome != expected {
					t.Fatalf("role step %d: %+v", step, out)
				}
			}
			if _, err = a.Repo.Transition(ctx, dispatch.RunID, Succeeded, "fixture candidate complete"); err != nil {
				t.Fatal(err)
			}
			if _, err = a.ProductionFinish(ctx, dispatch); err != nil {
				t.Fatal(err)
			}
			if _, err = a.ProductionFinish(ctx, dispatch); err != nil {
				t.Fatal("finish replay", err)
			}
		}
	}
	drive(3)
	plan, e = a.Repo.Production(ctx, plan.ID)
	if e != nil || len(plan.Artifacts) != 3 || calls.Load() != 6 {
		t.Fatal("three independent loops incomplete", len(plan.Artifacts), calls.Load(), e)
	}
	for _, artifact := range plan.Artifacts {
		if artifact.Disposition != "delivered" || !artifact.ContractPassed {
			t.Fatal(artifact)
		}
	}
	var analyst, researcher ProductionTask
	revs := map[string]int64{}
	for _, task := range plan.Tasks {
		revs[task.ID] = task.Revision
		if task.Spec.LocalID == "analyst" {
			analyst = task
		}
		if task.Spec.LocalID == "researcher" {
			researcher = task
		}
	}
	plan, e = a.Repo.AcceptCollaborationInput(ctx, ProductionInput{MessageID: uuid.NewString(), PlanID: plan.ID, ActorID: scope.ActorID, Kind: "rework", TaskIDs: []string{analyst.ID}, ExpectedPlanRevision: plan.Revision, ExpectedTaskRevisions: revs})
	if e != nil {
		t.Fatal(e)
	}
	for _, task := range plan.Tasks {
		if task.ID == researcher.ID && (task.RunID != researcher.RunID || task.Generation != 1) {
			t.Fatal("unaffected research was replaced")
		}
		if task.ID == analyst.ID && (task.RunID == analyst.RunID || task.Generation != 2) {
			t.Fatal("affected analyst not versioned")
		}
	}
	drive(2)
	plan, _ = a.Repo.Production(ctx, plan.ID)
	revs = map[string]int64{}
	for _, task := range plan.Tasks {
		revs[task.ID] = task.Revision
	}
	plan, e = a.Repo.AcceptCollaborationInput(ctx, ProductionInput{MessageID: uuid.NewString(), PlanID: plan.ID, ActorID: scope.ActorID, Kind: "finish", ExpectedPlanRevision: plan.Revision, ExpectedTaskRevisions: revs})
	if e != nil || plan.State != Succeeded {
		t.Fatal("explicit candidate-only closure failed", plan.State, e)
	}
	var takes int
	if e = a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM takes`).Scan(&takes); e != nil || takes != 0 {
		t.Fatal("candidate was adopted or registered as take", takes, e)
	}
	foreign := scope
	foreign.ActorID = uuid.NewString()
	if _, e = a.Repo.CollaborationDetail(ctx, plan.ID, foreign); e == nil {
		t.Fatal("private role sources leaked")
	}
}
