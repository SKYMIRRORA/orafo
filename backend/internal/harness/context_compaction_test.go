package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"net/http"
	"orafo/internal/gateway"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestContextPolicyStrictAndToolPairs(t *testing.T) {
	for _, raw := range []string{`{"schemaVersion":1,"algorithm":"context-extractive-v1","extra":true}`, `{"schemaVersion":1,"schemaVersion":1,"algorithm":"context-extractive-v1"}`, `{"schemaVersion":1}`} {
		var p ContextPolicyV1
		if json.Unmarshal([]byte(raw), &p) == nil {
			t.Fatal("invalid policy accepted")
		}
	}
	call := gateway.ToolCall{ID: "read", Type: "function"}
	call.Function.Name = "memory_search"
	messages := []gateway.Message{{Role: "assistant", Content: "待办，禁止改名", ToolCalls: []gateway.ToolCall{call}}, {Role: "tool", ToolCallID: "read", Content: "result"}}
	if !contextToolPairs(messages) || contextToolPairs(messages[:1]) || contextToolPairs(append(messages, messages[1])) {
		t.Fatal("tool pairing")
	}
	invalidRole := append([]gateway.Message{}, messages...)
	invalidRole[0].Role = "user"
	if contextToolPairs(invalidRole) {
		t.Fatal("tool call cannot originate in a user message")
	}
	invalidRole = append([]gateway.Message{}, messages...)
	invalidRole[1].ToolCalls = []gateway.ToolCall{call}
	if contextToolPairs(invalidRole) {
		t.Fatal("tool reply cannot start another call")
	}
	p := &ContextPolicyV1{1, contextAlgorithm}
	run := Run{ContextPolicy: p, Modality: "text", Scope: Scope{BranchID: uuid.NewString(), AllowedTools: []string{"context.resource.read"}}, Budget: Budget{MaxSteps: 2}}
	if e := validateContextPolicy(run); e != nil {
		t.Fatal(e)
	}
	run.FrozenPrompt = &FrozenPrompt{}
	if validateContextPolicy(run) == nil {
		t.Fatal("fixed prompt implicitly widened")
	}
}

// Original history is a synthetic fixture, with real PostgreSQL durable
// retrievals and settled attempt receipts. Only the following step calls the
// explicitly local HTTP mock; no actual provider is used.
func contextFixture(t *testing.T, steps int, prompts ...PromptDefinition) (*promptFixture, Run) {
	t.Helper()
	f := newPromptFixture(t)
	f.svc.SetStoryOutlineReauthenticate(func(r *http.Request, _ bool) (string, string, error) { return f.svc.identity(r) })
	ctx := context.Background()
	memoryTestCreate(t, f.a.Repo, f.scope, "tone", "原话不可重写，姓名林岚，拒绝红色。", nil)
	for i := 0; i < 65; i++ {
		memoryTestCreate(t, f.a.Repo, f.scope, fmt.Sprintf("other-%03d", i), fmt.Sprintf("scoped unused preference %03d", i), nil)
	}
	in := CreateRunRequest{ID: uuid.NewString(), SessionID: uuid.NewString(), ProjectID: f.scope.ProjectID, BranchID: f.scope.BranchID, TargetObjectID: f.scope.ObjectIDs[0], Goal: "姓名林岚，发音已纠正；拒绝红色。待办：核对来源，未审不能采用。", Modality: "text", Mode: "delegate", Budget: Budget{MaxSteps: 16, MaxOutputTokens: 512, MaxDurationSeconds: 300}, ContextPolicy: &ContextPolicyV1{1, contextAlgorithm}}
	if len(prompts) > 0 {
		in.Prompt = prompts[0]
	}
	post := f.http("POST", "/runs", in)
	if post.Code != 202 {
		t.Fatal(post.Code, post.Body.String())
	}
	var run Run
	if t.Name() == "TestContextCompactionPostgresContinueHTTPAndResources" {
		memoryTestWire(t, "context-create-request", in)
		memoryTestWire(t, "context-create-response", json.RawMessage(post.Body.Bytes()))
	}
	if e := json.Unmarshal(post.Body.Bytes(), &run); e != nil {
		t.Fatal(e)
	}
	if _, e := f.a.Repo.Transition(ctx, run.ID, Running, ""); e != nil {
		t.Fatal(e)
	}
	for step := 1; step <= steps; step++ {
		run, _ = f.a.Repo.Get(ctx, run.ID)
		call := gateway.ToolCall{ID: uuid.NewString(), Type: "function"}
		call.Function.Name = "memory_search"
		call.Function.Arguments = `{"query":"tone"}`
		message, e := f.a.Repo.ExecuteReadTool(ctx, run, call)
		if e != nil {
			t.Fatal(e)
		}
		op := fmt.Sprintf("%s-step-%04d", run.ID, step)
		_, e = f.s.Pool.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render) VALUES($1,$2,$3,'dispatching','{}','{"messages":[],"sources":[],"memoryIds":[]}');`, op, run.ID, step)
		if e != nil {
			t.Fatal(e)
		}
		_, e = f.s.Pool.Exec(ctx, `INSERT INTO runtime_budget(operation_id,run_id,token_limit,status) VALUES($1,$2,512,'reserved')`, op, run.ID)
		if e != nil {
			t.Fatal(e)
		}
		result := gateway.Result{Text: "仍待审看，不表示已采用。", ToolCalls: []gateway.ToolCall{call}, ToolMessages: []gateway.Message{message}, Outcome: "success"}
		if e = f.a.Repo.Settle(ctx, Attempt{OperationID: op, RunID: run.ID, Step: step, Status: "succeeded", Result: result}); e != nil {
			t.Fatal(e)
		}
	}
	run, _ = f.a.Repo.Get(ctx, run.ID)
	return f, run
}
func contextBase(t *testing.T, f *promptFixture, run Run, step int) PromptRender {
	t.Helper()
	ctx := context.Background()
	mem, pin, e := f.a.Repo.RetrieveStepMemories(ctx, run, step)
	if e != nil {
		t.Fatal(e)
	}
	base, e := Compile(run.Prompt, run.Goal, mem, 24000)
	if e != nil {
		t.Fatal(e)
	}
	BindMemoryRetrieval(&base, pin)
	if e = f.a.Repo.BindHistoryMemoryRetrievals(ctx, run, step, &base); e != nil {
		t.Fatal(e)
	}
	return base
}
func contextReadPath(run Run, id string) string {
	return "/runs/" + run.ID + "/context-snapshots/" + id + "?projectId=" + run.Scope.ProjectID + "&branchId=" + run.Scope.BranchID
}

func TestContextCompactionPostgresContinueHTTPAndResources(t *testing.T) {
	f, run := contextFixture(t, 6)
	ctx := context.Background()
	base := contextBase(t, f, run, 7)
	projected, e := f.a.Repo.ProjectContext(ctx, run, 7, base)
	if e != nil {
		t.Fatal(e)
	}
	if projected.ContextSnapshot == nil {
		t.Fatal("fixture did not require compaction")
	}
	v, e := f.a.Repo.ContextSnapshot(ctx, run.Scope, run.ID, projected.ContextSnapshot.ID)
	if e != nil {
		t.Fatal(e)
	}
	if v.State != "published" || v.Measurements.AfterBytes >= v.Measurements.BeforeBytes || v.Measurements.AfterEstimatedTokens >= v.Measurements.BeforeEstimatedTokens || v.Measurements.AfterBytes >= 96000 || len(v.Resources) != 4 || !reflect.DeepEqual(v.MemoryRetrievalPins, contextPins(base)) {
		t.Fatal("projection contract", v.Measurements, len(v.Resources))
	}
	if !strings.Contains(string(marshal(projected.Messages)), run.Goal) || !contextToolPairs(projected.Messages) {
		t.Fatal("goal or tools changed")
	}
	first := f.http("GET", contextReadPath(run, v.ID), nil)
	second := f.http("GET", contextReadPath(run, v.ID), nil)
	if first.Code != 200 || first.Body.String() != second.Body.String() {
		t.Fatal("GET recovery", first.Code, first.Body.String())
	}
	memoryTestWire(t, "context-http-snapshot", json.RawMessage(first.Body.Bytes()))
	resource := v.Resources[0]
	var text strings.Builder
	cursor := 0
	for {
		page, e := f.a.Repo.ContextResource(ctx, run.Scope, run.ID, v.ID, resource.ID, cursor)
		if e != nil {
			t.Fatal(e)
		}
		text.WriteString(page.Text)
		if page.NextCursor == nil {
			break
		}
		cursor = *page.NextCursor
	}
	if imageHash([]byte(text.String())) != resource.SHA256 || len(text.String()) != resource.Bytes {
		t.Fatal("page loss")
	}
	resourcePath := "/runs/" + run.ID + "/context-snapshots/" + v.ID + "/resources/" + resource.ID + "?projectId=" + run.Scope.ProjectID + "&branchId=" + run.Scope.BranchID + "&cursor=0"
	if got := f.http("GET", resourcePath, nil); got.Code != 200 {
		t.Fatal(got.Code, got.Body.String())
	} else {
		memoryTestWire(t, "context-http-resource", json.RawMessage(got.Body.Bytes()))
	}
	call := gateway.ToolCall{ID: uuid.NewString(), Type: "function"}
	call.Function.Name = "context_resource_read"
	call.Function.Arguments = string(marshal(contextPageInput{v.ID, resource.ID, 0}))
	reply, e := f.a.Repo.ExecuteReadTool(ctx, run, call)
	if e != nil {
		t.Fatal("read tool not callable", e)
	}
	var toolPage ContextResourcePageV1
	if e = json.Unmarshal([]byte(reply.Content), &toolPage); e != nil || reply.Role != "tool" || reply.ToolCallID != call.ID || toolPage.Resource != resource || toolPage.StartCodepoint != 0 {
		t.Fatal("read tool lost original identity", e)
	}
	memoryTestWire(t, "context-tool-page", toolPage)
	if f.calls.Load() != 0 {
		t.Fatal("projection called provider")
	}
	done, e := f.a.ExecuteStep(ctx, StepInput{run.ID, 7})
	if e != nil || done.Outcome != "completed" || f.calls.Load() != 1 {
		t.Fatal("actual next step", done, e, f.calls.Load())
	}
	repeat, e := f.a.ExecuteStep(ctx, StepInput{run.ID, 7})
	if e != nil || repeat.Outcome != "completed" || f.calls.Load() != 1 {
		t.Fatal("settled replay resubmitted", e)
	}
	var count int
	_ = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_context_snapshots WHERE run_id=$1`, run.ID).Scan(&count)
	if count != 1 {
		t.Fatal("duplicate snapshot", count)
	}
	memoryTestWire(t, "context-snapshot", v)
	memoryTestWire(t, "context-next-attempt", projected)
}

func TestContextCompactionConcurrentPublicationAndInputFence(t *testing.T) {
	f, run := contextFixture(t, 6)
	ctx := context.Background()
	base := contextBase(t, f, run, 7)
	var wg sync.WaitGroup
	results := make(chan PromptRender, 2)
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); v, e := f.a.Repo.ProjectContext(ctx, run, 7, base); results <- v; errs <- e }()
	}
	wg.Wait()
	close(errs)
	close(results)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	var projected PromptRender
	id := ""
	for v := range results {
		if id != "" && v.ContextSnapshot.ID != id {
			t.Fatal("identity drift")
		}
		id = v.ContextSnapshot.ID
		projected = v
	}
	originalPlan := run.PlanRevision
	in := Input{MessageID: uuid.NewString(), RunID: run.ID, Kind: "material", Text: "补充原文，不得改写姓名", ExpectedPlanRevision: run.PlanRevision}
	if _, e := f.a.Repo.AcceptInput(ctx, in); e != nil {
		t.Fatal(e)
	}
	current, e := f.a.Repo.ApplyInputs(ctx, run.ID)
	if e != nil || current.PlanRevision != originalPlan {
		t.Fatal(e)
	}
	attempt := contextAttempt(run, 7, projected)
	if owned, e := f.a.Repo.PrepareAttempt(ctx, current, attempt); e == nil || owned {
		t.Fatal("material changed without plan bump bypassed context fence")
	}
	var count int
	_ = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1 AND step=7`, run.ID).Scan(&count)
	if count != 0 || f.calls.Load() != 0 {
		t.Fatal("side effect after fence")
	}
}

func TestContextCompactionForgetAndScopeCannotRevive(t *testing.T) {
	f, run := contextFixture(t, 6)
	ctx := context.Background()
	projected, e := f.a.Repo.ProjectContext(ctx, run, 7, contextBase(t, f, run, 7))
	if e != nil {
		t.Fatal(e)
	}
	v, e := f.a.Repo.ContextSnapshot(ctx, run.Scope, run.ID, projected.ContextSnapshot.ID)
	if e != nil {
		t.Fatal(e)
	}
	foreign := run.Scope
	foreign.ActorID = uuid.NewString()
	if _, e = f.a.Repo.ContextSnapshot(ctx, foreign, run.ID, v.ID); e == nil {
		t.Fatal("foreign actor read")
	}
	foreign = run.Scope
	foreign.BranchID = uuid.NewString()
	if _, e = f.a.Repo.ContextSnapshot(ctx, foreign, run.ID, v.ID); e == nil {
		t.Fatal("foreign branch read")
	}
	id := v.MemoryIDs[0]
	if e = f.a.Repo.UpdateMemory(ctx, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.ActorID, id, 1, "deleted", ""); e != nil {
		t.Fatal(e)
	}
	gone, e := f.a.Repo.ContextSnapshot(ctx, run.Scope, run.ID, v.ID)
	if e != nil || !gone.PayloadDeleted || strings.Contains(string(marshal(gone)), "姓名林岚") {
		t.Fatal("snapshot not purged", e)
	}
	memoryTestWire(t, "context-forgotten-snapshot", gone)
	if _, e = f.a.Repo.ContextResource(ctx, run.Scope, run.ID, v.ID, v.Resources[0].ID, 0); e == nil {
		t.Fatal("forgotten page revived")
	}
	done, e := f.a.ExecuteStep(ctx, StepInput{run.ID, 7})
	if e != nil || done.Outcome != "failed" || !strings.Contains(done.Reason, "MEMORY_NEW_RUN_REQUIRED") || f.calls.Load() != 0 {
		t.Fatal("forgotten history resumed", done, e)
	}
}

func TestContextCompactionNoGainIsDurableAndNotRepeated(t *testing.T) {
	prompt := PromptDefinition{Sections: []Section{{ID: "original-required-material", Role: "user", Content: strings.Repeat("必须保留用户原文", 5500), Required: true}}}
	f, run := contextFixture(t, 0, prompt)
	ctx := context.Background()
	base := contextBase(t, f, run, 1)
	for i := 0; i < 2; i++ {
		if _, e := f.a.Repo.ProjectContext(ctx, run, 1, base); e == nil || !strings.Contains(e.Error(), "CONTEXT_REDUCTION_REQUIRED") {
			t.Fatal(e)
		}
	}
	var count int
	_ = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_context_snapshots WHERE run_id=$1 AND payload->>'state'='no_gain'`, run.ID).Scan(&count)
	if count != 1 || f.calls.Load() != 0 {
		t.Fatal("no gain repeated", count)
	}
}
