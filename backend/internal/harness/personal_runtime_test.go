package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func personalTestService(t *testing.T, a *Activities, p data.Principal) *Service {
	t.Helper()
	s := NewService(a.Repo.Pool, nil, a.Gateway)
	s.SetAuthorize(func(r *http.Request) (string, string, error) {
		actor := r.Header.Get("X-Test-Actor")
		if actor == "" {
			actor = p.UserID
		}
		return p.WorkspaceID, actor, nil
	})
	s.SetProjectAccess(func(ctx context.Context, w, u, project string) error {
		return (&data.Store{Pool: a.Repo.Pool}).CheckProject(ctx, data.Principal{WorkspaceID: w, UserID: u}, project)
	})
	return s
}
func personalHTTP(t *testing.T, s *Service, method, path string, body any, actor string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, bytes.NewReader(marshal(body)))
	if actor != "" {
		r.Header.Set("X-Test-Actor", actor)
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}
func personalTestTurn(t *testing.T, a *Activities, p data.Principal, text, project, branch, target string) (PersonalConversation, Run) {
	t.Helper()
	scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
	c, _, e := a.Repo.CreatePersonalConversation(context.Background(), scope, uuid.NewString(), "测试个人会话")
	if e != nil {
		t.Fatal(e)
	}
	run, _, e := a.Repo.CreatePersonalTurn(context.Background(), scope, c.ID, PersonalMessageRequest{ID: uuid.NewString(), RunID: uuid.NewString(), Text: text, ProjectID: project, BranchID: branch, TargetObjectID: target})
	if e != nil {
		t.Fatal(e)
	}
	return c, run
}
func personalRunSteps(t *testing.T, a *Activities, run Run) Run {
	t.Helper()
	ctx := context.Background()
	var e error
	run, e = a.Repo.Transition(ctx, run.ID, Running, "")
	if e != nil {
		t.Fatal(e)
	}
	for step := 1; step <= 6; step++ {
		result, e := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: step})
		if e != nil {
			t.Fatal(e)
		}
		if result.Outcome == "completed" {
			run, e = a.Repo.Transition(ctx, run.ID, Succeeded, "")
			if e != nil {
				t.Fatal(e)
			}
			return run
		}
		if result.Outcome != "continue" {
			t.Fatalf("unexpected step %d: %+v", step, result)
		}
	}
	t.Fatal("loop did not finish")
	return Run{}
}
func TestPersonalRuntimeToolLoopOwnerControlAndReload(t *testing.T) {
	a, store, p, _, _ := productionFixture(t)
	ctx := context.Background()
	var calls atomic.Int32
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in gateway.Request
		var raw struct {
			Messages []gateway.Message `json:"messages"`
		}
		if e := json.NewDecoder(r.Body).Decode(&raw); e != nil {
			t.Error(e)
		}
		in.Messages = raw.Messages
		n := calls.Add(1)
		if n == 3 {
			connection, _, e := w.(http.Hijacker).Hijack()
			if e != nil {
				t.Error(e)
				return
			}
			_ = connection.Close()
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if n == 1 {
			_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","tool_calls":[{"id":"list-1","type":"function","function":{"name":"project_list","arguments":"{\"query\":\"\"}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":10,"completion_tokens":10}}`))
			return
		}
		sawTool := false
		for _, m := range in.Messages {
			if m.Role == "tool" && m.ToolCallID == "list-1" && strings.Contains(m.Content, "production integration fixture") {
				sawTool = true
			}
		}
		if n == 2 && !sawTool {
			t.Error("second model request omitted the persisted real tool observation")
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"我查到了你的项目，可以继续讨论。"},"finish_reason":"stop"}],"usage":{"prompt_tokens":20,"completion_tokens":15}}`))
	}))
	defer mock.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: mock.URL + "/v1/chat/completions", Model: "synthetic-personal", APIKey: "synthetic-only", AllowHTTP: true}, Client: mock.Client()}
	c, run := personalTestTurn(t, a, p, "帮我看看有哪些项目", "", "", "")
	run = personalRunSteps(t, a, run)
	if calls.Load() != 2 || run.PersonalAgent == nil || run.Scope.ProjectID != "" || run.Result.Text == "" || len(run.Result.ArtifactRefs) != 0 {
		t.Fatalf("invalid personal result %+v calls=%d", run, calls.Load())
	}
	for _, table := range []string{"assets", "takes"} {
		var count int
		if e := store.Pool.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&count); e != nil || count != 0 {
			t.Fatalf("personal chat wrote %s: %d %v", table, count, e)
		}
	}
	scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
	defaultID := uuid.NewString()
	if _, _, e := a.Repo.CreatePersonalConversation(ctx, scope, defaultID, "新对话"); e != nil {
		t.Fatal(e)
	}
	if _, _, e := a.Repo.CreatePersonalTurn(ctx, scope, defaultID, PersonalMessageRequest{ID: uuid.NewString(), RunID: uuid.NewString(), Text: "先讨论个人智能体的真实工作方式"}); e != nil {
		t.Fatal(e)
	}
	if _, created, e := a.Repo.CreatePersonalConversation(ctx, scope, defaultID, "新对话"); e != nil || created {
		t.Fatal("first message broke original conversation create retry", e)
	}
	derived, e := a.Repo.PersonalConversation(ctx, scope, defaultID)
	if e != nil || derived.Title != "先讨论个人智能体的真实工作方式" {
		t.Fatal("conversation history title was not derived", e, derived)
	}
	turns, e := a.Repo.PersonalTurns(ctx, scope, c.ID)
	if e != nil || len(turns) != 1 || turns[0].Run.Result.Text != run.Result.Text {
		t.Fatal("reload lost final answer", e, turns)
	}
	// A second user in the same workspace cannot see any ordinary Run route.
	second := uuid.NewString()
	if _, e = store.Pool.Exec(ctx, `INSERT INTO users(id,name,password_hash) VALUES($1,'personal-peer','synthetic-unused')`, second); e != nil {
		t.Fatal(e)
	}
	if _, e = store.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'editor')`, uuid.NewString(), p.WorkspaceID, second); e != nil {
		t.Fatal(e)
	}
	svc := personalTestService(t, a, p)
	for _, path := range []string{"/runs/" + run.ID, "/runs/" + run.ID + "/events", "/runs/" + run.ID + "/attempts", "/runs/" + run.ID + "/inputs", "/personal/conversations/" + c.ID} {
		w := personalHTTP(t, svc, "GET", path, nil, second)
		if w.Code != 404 {
			t.Fatalf("private route %s status=%d %s", path, w.Code, w.Body.String())
		}
	}
	w := personalHTTP(t, svc, "POST", "/runs/"+run.ID+"/inputs", Input{MessageID: uuid.NewString(), Kind: "cancel", ExpectedPlanRevision: 1}, second)
	if w.Code != 404 {
		t.Fatal("foreign user altered run", w.Code, w.Body.String())
	}
	// The exact original message is recovered; another payload with its identity conflicts.
	var raw []byte
	if e = store.Pool.QueryRow(ctx, `SELECT request FROM personal_agent_turns WHERE run_id=$1`, run.ID).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	var original PersonalMessageRequest
	_ = json.Unmarshal(raw, &original)
	repeated, created, e := a.Repo.CreatePersonalTurn(ctx, scope, c.ID, original)
	if e != nil || created || repeated.ID != run.ID {
		t.Fatal("idempotent original not recovered", e)
	}
	original.Text = "different"
	if _, _, e = a.Repo.CreatePersonalTurn(ctx, scope, c.ID, original); e == nil {
		t.Fatal("changed original request accepted")
	}
	next, _, e := a.Repo.CreatePersonalTurn(ctx, scope, c.ID, PersonalMessageRequest{ID: uuid.NewString(), RunID: uuid.NewString(), Text: "继续讨论"})
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e = a.Repo.CreatePersonalTurn(ctx, scope, c.ID, PersonalMessageRequest{ID: uuid.NewString(), RunID: uuid.NewString(), Text: "并发新请求"}); e == nil {
		t.Fatal("active conversation accepted a competing turn")
	}
	busyResponse := personalHTTP(t, svc, "POST", "/personal/conversations/"+c.ID+"/messages", PersonalMessageRequest{ID: uuid.NewString(), RunID: uuid.NewString(), Text: "并发HTTP请求"}, "")
	if busyResponse.Code != 409 {
		t.Fatal("busy conversation violated HTTP conflict contract", busyResponse.Code, busyResponse.Body.String())
	}
	if _, e = a.Repo.AcceptInput(ctx, Input{RunID: next.ID, MessageID: uuid.NewString(), Kind: "pause", ExpectedPlanRevision: 1}); e != nil {
		t.Fatal(e)
	}
	if _, e = a.Repo.ApplyInputs(ctx, next.ID); e != nil {
		t.Fatal(e)
	}
	next, e = a.Repo.Transition(ctx, next.ID, Paused, "")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = a.Repo.AcceptInput(ctx, Input{RunID: next.ID, MessageID: uuid.NewString(), Kind: "resume", ExpectedPlanRevision: 1}); e != nil {
		t.Fatal(e)
	}
	next, e = a.Repo.ApplyInputs(ctx, next.ID)
	if e != nil || next.State != Queued || next.Control != "" {
		t.Fatal("resume lost original run", e, next)
	}
	if _, e = a.Repo.AcceptInput(ctx, Input{RunID: next.ID, MessageID: uuid.NewString(), Kind: "cancel", ExpectedPlanRevision: 1}); e != nil {
		t.Fatal(e)
	}
	if _, e = a.ExecuteStep(ctx, StepInput{RunID: next.ID, Step: 1}); e != nil {
		t.Fatal(e)
	}
	if calls.Load() != 2 {
		t.Fatal("cancelled run called provider")
	}
	_, unknown := personalTestTurn(t, a, p, "模拟原请求响应丢失", "", "", "")
	if _, e = a.Repo.Transition(ctx, unknown.ID, Running, ""); e != nil {
		t.Fatal(e)
	}
	first, e := a.ExecuteStep(ctx, StepInput{RunID: unknown.ID, Step: 1})
	if e != nil || first.Outcome != "unknown_outcome" {
		t.Fatal("lost response was not held", e, first)
	}
	secondResult, e := a.ExecuteStep(ctx, StepInput{RunID: unknown.ID, Step: 1})
	if e != nil || secondResult.Outcome != "unknown_outcome" || calls.Load() != 3 {
		t.Fatal("unknown original was resent", e, secondResult, calls.Load())
	}
}

func TestPersonalMemoryHistoryAndInFlightWithdrawal(t *testing.T) {
	a, store, p, _, _ := productionFixture(t)
	ctx := context.Background()
	scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
	memory, e := store.CreatePersonalMemory(ctx, p, data.CreatePersonalMemory{ID: uuid.NewString(), MessageID: uuid.NewString(), Text: "偏好秘密标记紫色自然光"})
	if e != nil {
		t.Fatal(e)
	}
	c, old := personalTestTurn(t, a, p, "原来讨论的故事是一片森林", "", "", "")
	if _, e = a.Repo.Transition(ctx, old.ID, Running, ""); e != nil {
		t.Fatal(e)
	}
	toolMessages := []gateway.Message{{Role: "tool", ToolCallID: "memory-1", Content: string(marshal(map[string]any{"memories": []data.PersonalMemory{memory}}))}}
	memoryCall := gateway.ToolCall{ID: "memory-1", Type: "function"}
	memoryCall.Function.Name = "personal_memory_search"
	memoryCall.Function.Arguments = `{"query":""}`
	result := gateway.Result{Text: "旧助手秘密标记紫色自然光", ToolMessages: toolMessages, ToolCalls: []gateway.ToolCall{memoryCall}}
	originalRender, e := a.Repo.compilePersonal(ctx, old)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = store.Pool.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render,result) VALUES($1,$2,1,'succeeded','{}',$3,$4)`, old.ID+"-step-0001", old.ID, marshal(originalRender), marshal(result)); e != nil {
		t.Fatal(e)
	}
	if _, e = store.Pool.Exec(ctx, `UPDATE runtime_runs SET result=$2 WHERE id=$1`, old.ID, marshal(gateway.Result{Text: result.Text})); e != nil {
		t.Fatal(e)
	}
	if _, e = a.Repo.Transition(ctx, old.ID, Succeeded, ""); e != nil {
		t.Fatal(e)
	}
	if _, e = store.SavePersonalProfile(ctx, p, data.PatchPersonalProfile{MessageID: uuid.NewString(), ExpectedRevision: 0, Name: "新名字", Instructions: "用清晰中文"}); e != nil {
		t.Fatal(e)
	}
	if _, e = store.CreatePersonalMemory(ctx, p, data.CreatePersonalMemory{ID: uuid.NewString(), MessageID: uuid.NewString(), Text: "新增偏好短句"}); e != nil {
		t.Fatal(e)
	}
	next, _, e := a.Repo.CreatePersonalTurn(ctx, scope, c.ID, PersonalMessageRequest{ID: uuid.NewString(), RunID: uuid.NewString(), Text: "继续刚才的故事"})
	if e != nil {
		t.Fatal(e)
	}
	render, e := a.Repo.compilePersonal(ctx, next)
	if e != nil || !strings.Contains(string(marshal(render.Messages)), "原来讨论的故事是一片森林") || !strings.Contains(string(marshal(render.Messages)), result.Text) {
		t.Fatal("normal preference edits lost conversation", e, render)
	}
	// B inherits A's memory through the answer, without making its own memory
	// tool call. The persisted render must carry that transitive dependency.
	if _, e = a.Repo.Transition(ctx, next.ID, Running, ""); e != nil {
		t.Fatal(e)
	}
	if _, e = store.Pool.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render,result) VALUES($1,$2,1,'succeeded','{}',$3,$4)`, next.ID+"-step-0001", next.ID, marshal(render), marshal(gateway.Result{Text: "衍生秘密标记紫色自然光"})); e != nil {
		t.Fatal(e)
	}
	if _, e = store.Pool.Exec(ctx, `UPDATE runtime_runs SET result=$2 WHERE id=$1`, next.ID, marshal(gateway.Result{Text: "衍生秘密标记紫色自然光"})); e != nil {
		t.Fatal(e)
	}
	if _, e = a.Repo.Transition(ctx, next.ID, Succeeded, ""); e != nil {
		t.Fatal(e)
	}
	next, _, e = a.Repo.CreatePersonalTurn(ctx, scope, c.ID, PersonalMessageRequest{ID: uuid.NewString(), RunID: uuid.NewString(), Text: "接着说这个故事"})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = store.DeletePersonalMemory(ctx, p, memory.ID, data.DeletePersonalMemory{MessageID: uuid.NewString(), ExpectedRevision: memory.Revision}); e != nil {
		t.Fatal(e)
	}
	render, e = a.Repo.compilePersonal(ctx, next)
	encoded := string(marshal(render.Messages))
	if e != nil || !strings.Contains(encoded, "原来讨论的故事是一片森林") || strings.Contains(encoded, result.Text) || strings.Contains(encoded, "衍生秘密标记紫色自然光") || len(render.Excluded) < 2 {
		t.Fatal("forgetting did not preserve user/remove tainted assistant", e, render)
	}
	// A previously compiled request cannot win a race against forgetting.
	if _, e = a.Repo.Transition(ctx, next.ID, Running, ""); e != nil {
		t.Fatal(e)
	}
	stale := Attempt{RunID: next.ID, Step: 1, OperationID: next.ID + "-step-0001", Request: gateway.Request{Modality: "text", Count: 1, MaxOutputTokens: 4000}, Render: PromptRender{PersonalMemorySources: map[string]int64{memory.ID: memory.Revision}}}
	if _, e = a.Repo.PrepareAttempt(ctx, next, stale); e == nil {
		t.Fatal("forgotten render admitted")
	}
	// An in-progress original tool exchange is held before the next model call.
	if _, e = store.Pool.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render,result) VALUES($1,$2,1,'succeeded','{}','{}',$3)`, next.ID+"-step-0001", next.ID, marshal(gateway.Result{ToolCalls: []gateway.ToolCall{memoryCall}, ToolMessages: toolMessages})); e != nil {
		t.Fatal(e)
	}
	if _, e = a.Repo.compilePersonal(ctx, next); e == nil || !strings.Contains(e.Error(), "PERSONAL_MEMORY_REVOKED") {
		t.Fatal("in-flight forgotten memory was replayed", e)
	}
	if _, e = store.Pool.Exec(ctx, `UPDATE runtime_attempts SET render=$2,result=$3 WHERE run_id=$1`, next.ID, marshal(PromptRender{PersonalMemorySources: map[string]int64{memory.ID: memory.Revision}}), marshal(gateway.Result{Text: "上一文本步骤继承了秘密来源"})); e != nil {
		t.Fatal(e)
	}
	if _, e = a.Repo.compilePersonal(ctx, next); e == nil || !strings.Contains(e.Error(), "PERSONAL_MEMORY_REVOKED") {
		t.Fatal("in-flight inherited render dependency was replayed", e)
	}
}

func TestPersonalImageProposalConfirmRejectStableChildAndTargetFence(t *testing.T) {
	a, store, p, project, _ := productionFixture(t)
	ctx := context.Background()
	if _, e := store.Pool.Exec(ctx, `UPDATE briefs SET aspect_ratio='1:1' WHERE project_id=$1`, project.ID); e != nil {
		t.Fatal(e)
	}
	target := uuid.NewString()
	payload := marshal(map[string]any{"id": target, "type": "design", "title": "测试图文", "content": "森林"})
	if _, e := store.Execute(ctx, p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), Type: "entity.create", SchemaVersion: 1, WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Payload: payload}); e != nil {
		t.Fatal(e)
	}
	var imageCalls atomic.Int32
	var pngBytes bytes.Buffer
	if e := png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 1024, 1024))); e != nil {
		t.Fatal(e)
	}
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		imageCalls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"b64_json": base64.StdEncoding.EncodeToString(pngBytes.Bytes())}}})
	}))
	defer mock.Close()
	a.Gateway = &gateway.Gateway{Image: gateway.Channel{Endpoint: mock.URL + "/v1/images/generations", Model: "image-01", APIKey: "synthetic-only", AllowHTTP: true}, Client: mock.Client()}
	svc := personalTestService(t, a, p)
	makeProposal := func(text string) (PersonalConversation, Run, PersonalProposal) {
		c, run := personalTestTurn(t, a, p, text, project.ID, project.BranchID, target)
		var e error
		run, e = a.Repo.Transition(ctx, run.ID, Running, "")
		if e != nil {
			t.Fatal(e)
		}
		proposal, e := a.proposePersonalImage(ctx, run, "image-1", "一片清晨森林")
		if e != nil {
			t.Fatal(e)
		}
		if _, e = a.Repo.Transition(ctx, run.ID, Succeeded, ""); e != nil {
			t.Fatal(e)
		}
		return c, run, proposal
	}
	c, run, proposal := makeProposal("为当前卡生成一张图片")
	if imageCalls.Load() != 0 || proposal.State != "pending" || proposal.TargetTitle != "测试图文" {
		t.Fatal("proposal dispatched provider")
	}
	// The public child id cannot be stolen by the ordinary generation route.
	steal := personalHTTP(t, svc, "POST", "/runs", CreateRunRequest{ID: proposal.ChildRunID, ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, Goal: proposal.Prompt, Modality: "image", Mode: "delegate", Size: "1024x1024", Budget: Budget{MaxSteps: 1, MaxImages: 1}}, "")
	if steal.Code < 400 {
		t.Fatal("unapproved reserved child was admitted", steal.Body.String())
	}
	base := "/personal/conversations/" + c.ID + "/proposals/" + proposal.ID
	confirm := map[string]any{"messageId": uuid.NewString(), "expectedRevision": 1, "quoteToken": proposal.QuoteToken}
	w := personalHTTP(t, svc, "POST", base+"/confirm", confirm, "")
	if w.Code != 200 {
		t.Fatalf("confirmation %d %s", w.Code, w.Body.String())
	}
	var confirmed struct {
		Proposal PersonalProposal `json:"proposal"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &confirmed)
	if confirmed.Proposal.ChildRunID != proposal.ChildRunID || confirmed.Proposal.DeliveryState != "producing" || confirmed.Proposal.ChildRun == nil {
		t.Fatal("confirmation did not bind real child", w.Body.String())
	}
	child := *confirmed.Proposal.ChildRun
	if child.PersonalImageProposalID != proposal.ID {
		t.Fatal("child missing private origin")
	}
	w = personalHTTP(t, svc, "POST", base+"/confirm", confirm, "")
	if w.Code != 200 {
		t.Fatal("repeat confirmation failed", w.Code, w.Body.String())
	}
	child = personalRunSteps(t, a, child)
	if imageCalls.Load() != 1 || len(child.Result.ArtifactRefs) != 1 {
		t.Fatal("one stable image was not delivered", imageCalls.Load(), child)
	}
	reloaded, e := a.Repo.PersonalTurns(ctx, Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}, c.ID)
	if e != nil || len(reloaded) != 1 || reloaded[0].Run.ID != run.ID || reloaded[0].Proposals[0].DeliveryState != "candidate_ready" || reloaded[0].Proposals[0].TargetTitle != "测试图文" || len(reloaded[0].Proposals[0].ArtifactRefs) != 2 {
		t.Fatal("reload failed to derive real candidate", e, reloaded)
	}
	var selected bool
	if e = store.Pool.QueryRow(ctx, `SELECT selected FROM takes WHERE id::text=$1`, strings.TrimPrefix(child.Result.ArtifactRefs[0], "take:")).Scan(&selected); e != nil || selected {
		t.Fatal("personal image adopted itself", e)
	}
	for _, entry := range []struct {
		state    State
		delivery string
	}{{Queued, "producing"}, {Running, "producing"}, {WaitingInput, "unknown"}, {WaitingApproval, "unknown"}, {WaitingExternal, "unknown"}, {Paused, "unknown"}, {Pausing, "unknown"}, {CancelRequested, "unknown"}, {Interrupted, "unknown"}, {Failed, "failed"}, {Cancelled, "cancelled"}, {Succeeded, "candidate_ready"}} {
		t.Run("delivery_"+string(entry.state), func(t *testing.T) {
			if _, err := store.Pool.Exec(ctx, `UPDATE runtime_runs SET state=$2 WHERE id=$1`, child.ID, entry.state); err != nil {
				t.Fatal(err)
			}
			projection := confirmed.Proposal
			if err := a.Repo.projectPersonalProposal(ctx, &projection); err != nil || projection.DeliveryState != entry.delivery || projection.ChildRun == nil || projection.ChildRun.State != entry.state {
				t.Fatal("projection misrepresented child facts", err, projection)
			}
		})
	}
	c, _, proposal = makeProposal("为当前卡画一张图")
	base = "/personal/conversations/" + c.ID + "/proposals/" + proposal.ID
	reject := map[string]any{"messageId": uuid.NewString(), "expectedRevision": 1}
	w = personalHTTP(t, svc, "POST", base+"/reject", reject, "")
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	w = personalHTTP(t, svc, "POST", base+"/confirm", map[string]any{"messageId": uuid.NewString(), "expectedRevision": 2, "quoteToken": proposal.QuoteToken}, "")
	if w.Code != 409 {
		t.Fatal("rejected proposal confirmed", w.Code, w.Body.String())
	}
	// Decision, child, event and outbox must all roll back when admission fails.
	c, _, proposal = makeProposal("为当前卡生成一张图片")
	base = "/personal/conversations/" + c.ID + "/proposals/" + proposal.ID
	atomicInput := map[string]any{"messageId": uuid.NewString(), "expectedRevision": 1, "quoteToken": proposal.QuoteToken}
	svc.Repo.LoadBrief = func(context.Context, Scope) (domain.BriefInputSnapshot, error) {
		return domain.BriefInputSnapshot{}, errors.New("synthetic admission failure")
	}
	w = personalHTTP(t, svc, "POST", base+"/confirm", atomicInput, "")
	if w.Code < 400 {
		t.Fatal("failed admission was accepted")
	}
	assertPending := func() {
		t.Helper()
		var state string
		var revision int64
		var child, decision bool
		if e = store.Pool.QueryRow(ctx, `SELECT state,revision,EXISTS(SELECT 1 FROM runtime_runs WHERE id=$2),EXISTS(SELECT 1 FROM personal_agent_proposal_inputs WHERE message_id=$3) FROM personal_agent_proposals WHERE id=$1`, proposal.ID, proposal.ChildRunID, atomicInput["messageId"]).Scan(&state, &revision, &child, &decision); e != nil || state != "pending" || revision != 1 || child || decision {
			t.Fatal("partial confirmation survived failed transaction", e, state, revision, child, decision)
		}
	}
	assertPending()
	// Failure inside shared Create admission occurs after the decision update,
	// proving that its transaction rolls the decision back as well.
	svc.Repo.LoadBrief = nil
	if _, e = store.Pool.Exec(ctx, `UPDATE projects SET paused_at=now(),paused_by=$2,pause_reason='synthetic admission pause' WHERE id=$1`, project.ID, p.UserID); e != nil {
		t.Fatal(e)
	}
	w = personalHTTP(t, svc, "POST", base+"/confirm", atomicInput, "")
	if w.Code < 400 {
		t.Fatal("paused-project child admitted")
	}
	assertPending()
	if _, e = store.Pool.Exec(ctx, `UPDATE projects SET paused_at=NULL,paused_by=NULL,pause_reason='' WHERE id=$1`, project.ID); e != nil {
		t.Fatal(e)
	}
	cancelled, cancel := context.WithCancel(ctx)
	svc.Repo.LoadBrief = func(context.Context, Scope) (domain.BriefInputSnapshot, error) {
		cancel()
		return domain.BriefInputSnapshot{}, context.Canceled
	}
	cancelRequest := httptest.NewRequest("POST", base+"/confirm", bytes.NewReader(marshal(atomicInput))).WithContext(cancelled)
	cancelResponse := httptest.NewRecorder()
	svc.Handler().ServeHTTP(cancelResponse, cancelRequest)
	assertPending()
	svc.Repo.LoadBrief = nil
	w = personalHTTP(t, svc, "POST", base+"/confirm", atomicInput, "")
	if w.Code != 200 {
		t.Fatal("retry original decision after rollback failed", w.Code, w.Body.String())
	}
	var gaps int
	if e = store.Pool.QueryRow(ctx, `SELECT count(*) FROM personal_agent_proposals p WHERE state='confirmed' AND NOT EXISTS(SELECT 1 FROM runtime_runs r WHERE r.id=p.child_run_id)`).Scan(&gaps); e != nil || gaps != 0 {
		t.Fatal("confirmed intent without child exists", e, gaps)
	}
	c, _, proposal = makeProposal("为当前卡生成一张图片")
	base = "/personal/conversations/" + c.ID + "/proposals/" + proposal.ID
	if _, e = store.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision+1 WHERE id=$1`, target); e != nil {
		t.Fatal(e)
	}
	w = personalHTTP(t, svc, "POST", base+"/confirm", map[string]any{"messageId": uuid.NewString(), "expectedRevision": 1, "quoteToken": proposal.QuoteToken}, "")
	if w.Code != 409 {
		t.Fatal("stale target admitted", w.Code, w.Body.String())
	}
	if imageCalls.Load() != 1 {
		t.Fatal("rejection or stale confirmation generated images")
	}
}

func TestPersonalLegacyPlannerHasNoToolsOrArtifacts(t *testing.T) {
	a, _, p, project, create := productionFixture(t)
	target := create("本机草稿")
	var calls atomic.Int32
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		if tools, ok := req["tools"].([]any); ok && len(tools) > 0 {
			t.Error("frozen legacy planner received project tools")
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"reply\":\"已理解\"}"},"finish_reason":"stop"}]}`))
	}))
	defer mock.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: mock.URL, Model: "synthetic-only", APIKey: "synthetic-only", AllowHTTP: true}, Client: mock.Client()}
	svc := personalTestService(t, a, p)
	id := uuid.NewString()
	w := personalHTTP(t, svc, "POST", "/runs", CreateRunRequest{ID: id, ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, Goal: "[[xiaopai-assistant:v1]]\n只返回JSON", Modality: "text", Mode: "delegate", Budget: Budget{MaxSteps: 1, MaxOutputTokens: 4000, MaxDurationSeconds: 300}}, "")
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	run, e := a.Repo.Get(context.Background(), id)
	if e != nil || len(run.Scope.AllowedTools) != 0 || keepTextDraft(run) {
		t.Fatal("legacy frozen plan not isolated", e, run)
	}
	a.Sink = func(context.Context, Run, string, gateway.Artifact) (string, error) {
		t.Error("legacy planner wrote an artifact")
		return "", nil
	}
	run = personalRunSteps(t, a, run)
	if calls.Load() != 1 || len(run.Result.ArtifactRefs) != 0 {
		t.Fatal("legacy plan was not a single text reply")
	}
}

func TestPersonalAdmissionAndAttemptUseOneConnection(t *testing.T) {
	a, _, p, project, _ := productionFixture(t)
	cfg := a.Repo.Pool.Config()
	cfg.MaxConns = 1
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	one, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer one.Close()
	repo := NewRepository(one)
	scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
	c, _, e := repo.CreatePersonalConversation(ctx, scope, uuid.NewString(), "单连接池")
	if e != nil {
		t.Fatal(e)
	}
	in := PersonalMessageRequest{ID: uuid.NewString(), RunID: uuid.NewString(), Text: "讨论当前项目", ProjectID: project.ID, BranchID: project.BranchID}
	run, _, e := repo.CreatePersonalTurn(ctx, scope, c.ID, in)
	if e != nil {
		t.Fatal("personal admission borrowed a second connection", e)
	}
	if _, _, e = repo.CreatePersonalTurn(ctx, scope, c.ID, in); e != nil {
		t.Fatal("original message replay borrowed a second connection", e)
	}
	if _, e = repo.Transition(ctx, run.ID, Running, ""); e != nil {
		t.Fatal(e)
	}
	render, e := repo.compilePersonal(ctx, run)
	if e != nil {
		t.Fatal(e)
	}
	owned, e := repo.PrepareAttempt(ctx, run, Attempt{RunID: run.ID, Step: 1, OperationID: run.ID + "-step-0001", Request: gateway.Request{Modality: "text", Count: 1, MaxOutputTokens: 4000}, Render: render})
	if e != nil || !owned {
		t.Fatal("attempt borrowed a second connection", e)
	}
	if _, e = repo.PersonalTurns(ctx, scope, c.ID); e != nil {
		t.Fatal(e)
	}
}
