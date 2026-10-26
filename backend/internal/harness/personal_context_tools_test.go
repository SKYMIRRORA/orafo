package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/data"
	"orafo/internal/gateway"
)

func TestPersonalContextToolsAreReadOnlyAndKeepLegacyScope(t *testing.T) {
	seen := map[string]bool{}
	for _, def := range personalContextToolDefinitions() {
		if def.Name == "" || seen[def.Name] || def.EffectClass != "read" {
			t.Fatal("invalid context capability", def)
		}
		seen[def.Name] = true
	}
	if len(seen) != 3 {
		t.Fatal(seen)
	}
	legacy := Scope{AllowedTools: []string{"project_list", "current_project_read", "image_propose"}}
	for _, tool := range personalSchemas(legacy, "继续原来的讨论") {
		name := tool.(map[string]any)["function"].(map[string]any)["name"].(string)
		if seen[name] {
			t.Fatal("legacy run gained a context tool", name)
		}
	}
	tail := canvasTextPage("甲🙂乙𠮷丙", 2, 3)
	if tail["text"] != "乙𠮷丙" || tail["complete"] != false || tail["truncated"] != false || tail["omittedBeforeCharacters"] != 2 || tail["omittedAfterCharacters"] != 0 {
		t.Fatal("last page claimed the unread prefix", tail)
	}
	full := canvasTextPage("甲🙂乙𠮷丙", 0, 20)
	if full["complete"] != true || full["totalCharacters"] != 5 {
		t.Fatal(full)
	}
}

func TestPersonalContextLoopPolicyRejectsUnknownAndLegacyExpansion(t *testing.T) {
	for _, version := range []int{-1, 2, 9} {
		run := Run{PersonalAgent: &PersonalAgentBindingV1{LoopPolicyVersion: version}}
		if _, err := (&Repository{}).compilePersonal(context.Background(), run); err == nil || !strings.Contains(err.Error(), "PERSONAL_LOOP_POLICY_INVALID") {
			t.Fatal("unknown policy reached context compilation", version, err)
		}
		if _, err := (&Activities{}).executePersonalTool(context.Background(), run, personalContextCall("current_project_read", map[string]any{})); err == nil || !strings.Contains(err.Error(), "PERSONAL_LOOP_POLICY_INVALID") {
			t.Fatal("unknown policy reached actual tool admission", version, err)
		}
	}
	for _, name := range []string{"current_objects_list", "current_object_read", "conversation_history_read"} {
		run := Run{PersonalAgent: &PersonalAgentBindingV1{}, Scope: Scope{AllowedTools: []string{name}}}
		if err := validatePersonalLoopPolicy(run); err == nil {
			t.Fatal("legacy policy gained a new tool", name)
		}
	}
	for _, version := range []int{0, 1} {
		if err := validatePersonalLoopPolicy(Run{PersonalAgent: &PersonalAgentBindingV1{LoopPolicyVersion: version}, Scope: Scope{AllowedTools: []string{"current_project_read"}}}); err != nil {
			t.Fatal("supported original policy rejected", version, err)
		}
	}
}

func TestPersonalContextHistoryCursorBindsOriginalRunPrefix(t *testing.T) {
	run := Run{ID: uuid.NewString(), Scope: Scope{WorkspaceID: uuid.NewString(), ActorID: uuid.NewString()}, PersonalAgent: &PersonalAgentBindingV1{ConversationID: uuid.NewString(), ProjectID: uuid.NewString(), BranchID: uuid.NewString()}}
	cursor := personalContextHistoryCursor{Version: 1, ScopeDigest: personalContextHistoryDigest(run, 17), HeadOrder: 17, TurnOrder: 8, Role: "user", Offset: 3}
	raw := personalContextHistoryEncode(cursor)
	if got, err := personalContextHistoryDecode(raw, run, 17); err != nil || got != cursor {
		t.Fatal(got, err)
	}
	other := run
	other.ID = uuid.NewString()
	if _, err := personalContextHistoryDecode(raw, other, 17); err == nil {
		t.Fatal("cursor transferred to a new run")
	}
	if _, err := personalContextHistoryDecode(raw, run, 18); err == nil {
		t.Fatal("cursor extended a fixed history prefix")
	}
	for _, mutate := range []func(*personalContextHistoryCursor){func(c *personalContextHistoryCursor) { c.TurnOrder = 18 }, func(c *personalContextHistoryCursor) { c.Offset = -1 }, func(c *personalContextHistoryCursor) { c.Role = "system" }} {
		bad := cursor
		mutate(&bad)
		if _, err := personalContextHistoryDecode(personalContextHistoryEncode(bad), run, 17); err == nil {
			t.Fatal("invalid history locator accepted", bad)
		}
	}
	message := gateway.Message{Role: "tool", Content: string(marshal(map[string]any{"kind": personalHistoryToolKind, "memorySources": map[string]int64{"original-memory": 3}, "sandboxReports": map[string]string{"original-inspection": "hash"}}))}
	memories, reports := personalContextMessageSources([]gateway.Message{message})
	if memories["original-memory"] != 3 || reports["original-inspection"] != "hash" || personalMemoryMessageSources([]gateway.Message{message})["original-memory"] != 3 {
		t.Fatal("transitive history source was lost", memories, reports)
	}
}

func personalContextCall(name string, args any) gateway.ToolCall {
	call := gateway.ToolCall{ID: uuid.NewString(), Type: "function"}
	call.Function.Name, call.Function.Arguments = name, string(marshal(args))
	return call
}

func TestPersonalContextObjectSourcesRequireRealCallReceiptAndCoverage(t *testing.T) {
	id := uuid.NewString()
	run := Run{PersonalAgent: &PersonalAgentBindingV1{LoopPolicyVersion: 1, ProjectID: uuid.NewString(), BranchID: uuid.NewString()}, Scope: Scope{AllowedTools: []string{"current_object_read"}}}
	call := personalContextCall("current_object_read", map[string]any{"objectId": id, "expectedRevision": 1, "offset": 1, "limit": 2})
	value := map[string]any{"contextReadKind": "current_object_read", "projectId": run.PersonalAgent.ProjectID, "branchId": run.PersonalAgent.BranchID, "objectId": id, "revision": 1, "content": canvasObservedTextPage("🙂𠮷", 1, 2, 3)}
	prose := gateway.Message{Role: "assistant", Content: string(marshal(value))}
	if pins, err := personalContextObjectPins(run, []gateway.Message{prose}); err != nil || len(pins) != 0 {
		t.Fatal("assistant prose invented read evidence", pins, err)
	}
	reply := gateway.Message{Role: "tool", ToolCallID: call.ID, Content: string(marshal(value))}
	if pins, err := personalContextObjectPins(run, []gateway.Message{reply}); err != nil || len(pins) != 0 {
		t.Fatal("unpaired tool message became evidence", pins, err)
	}
	request := gateway.Message{Role: "assistant", ToolCalls: []gateway.ToolCall{call}}
	pins, err := personalContextObjectPins(run, []gateway.Message{request, reply})
	if err != nil || pins[id].Revision != 1 || !pins[id].PreviewOnly {
		t.Fatal("actual partial receipt lost its distinction", pins, err)
	}
	if _, err = personalContextObjectPins(run, []gateway.Message{request, reply, request, reply}); err != nil {
		t.Fatal("equal durable receipt replay was rejected", err)
	}
	denied := reply
	denied.Content = `{"outcome":"denied","reason":"SOURCE_REVISION_CONFLICT"}`
	if pins, err = personalContextObjectPins(run, []gateway.Message{request, denied}); err != nil || len(pins) != 0 {
		t.Fatal("denial was misrepresented as a read fact", pins, err)
	}
	value["content"].(map[string]any)["complete"] = true
	reply.Content = string(marshal(value))
	if _, err = personalContextObjectPins(run, []gateway.Message{request, reply}); err == nil {
		t.Fatal("tail page asserted complete original text")
	}
	value["content"] = canvasObservedTextPage("🙂𠮷", 1, 2, 3)
	value["branchId"] = uuid.NewString()
	reply.Content = string(marshal(value))
	if _, err = personalContextObjectPins(run, []gateway.Message{request, reply}); err == nil {
		t.Fatal("cross-branch tool receipt accepted")
	}
}

func TestPersonalContextLegacyOverviewRequiresOriginalPreviewPins(t *testing.T) {
	run := Run{PersonalAgent: &PersonalAgentBindingV1{ProjectID: uuid.NewString(), BranchID: uuid.NewString()}, Scope: Scope{AllowedTools: []string{"current_project_read"}}}
	id := uuid.NewString()
	call := personalContextCall("current_project_read", map[string]any{})
	request := gateway.Message{Role: "assistant", ToolCalls: []gateway.ToolCall{call}}
	value := map[string]any{"projectId": run.PersonalAgent.ProjectID, "branchId": run.PersonalAgent.BranchID, "cards": []any{map[string]any{"id": id, "revision": 2, "text": "旧概览片段"}}}
	check := func() (map[string]personalContextObjectPin, error) {
		return personalContextObjectPins(run, []gateway.Message{request, {Role: "tool", ToolCallID: call.ID, Content: string(marshal(value))}})
	}
	pins, err := check()
	if err != nil || len(pins) != 1 || pins[id].Revision != 2 || !pins[id].PreviewOnly || pins[id].LegacyPreview == nil || *pins[id].LegacyPreview != "旧概览片段" {
		t.Fatal("legacy actual receipt lost scoped preview evidence", pins, err)
	}
	delete(value, "branchId")
	if _, err = check(); err == nil {
		t.Fatal("legacy missing scope was silently exempted")
	}
	value["branchId"] = run.PersonalAgent.BranchID
	value["cards"] = []any{map[string]any{"id": id, "text": "旧概览片段"}}
	if _, err = check(); err == nil {
		t.Fatal("legacy missing revision was silently exempted")
	}
	delete(value, "cards")
	if _, err = check(); err == nil {
		t.Fatal("legacy unknown coverage was silently exempted")
	}
}

func TestPersonalContextPGLegacyOverviewFencesSafeOriginalPreview(t *testing.T) {
	a, store, p, project, create := productionFixture(t)
	ctx := context.Background()
	plain := create("真实正文🙂")
	wrappedContent := string(marshal(map[string]any{"format": "orafo-script-v1", "text": "安全正文", "chatSessions": []any{"PRIVATE_EMBEDDED_CHAT"}}))
	wrapped := create(wrappedContent)
	run := Run{Scope: Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, AllowedTools: []string{"current_project_read"}}, PersonalAgent: &PersonalAgentBindingV1{ProjectID: project.ID, BranchID: project.BranchID}}
	check := func(id, text string) error {
		t.Helper()
		call := personalContextCall("current_project_read", map[string]any{})
		value := map[string]any{"projectId": project.ID, "branchId": project.BranchID, "cards": []any{map[string]any{"id": id, "revision": 1, "text": text}}}
		messages := []gateway.Message{{Role: "assistant", ToolCalls: []gateway.ToolCall{call}}, {Role: "tool", ToolCallID: call.ID, Content: string(marshal(value))}}
		tx, err := store.Pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		return a.Repo.lockPersonalContextObjectSourcesTx(ctx, tx, run, messages)
	}
	if err := check(plain, "真实正文🙂"); err != nil {
		t.Fatal("safe unchanged legacy preview rejected", err)
	}
	if err := check(wrapped, "安全正文"); err != nil {
		t.Fatal("safe visible script projection rejected", err)
	}
	if err := check(wrapped, wrappedContent); err == nil || !strings.Contains(err.Error(), "PERSONAL_CONTEXT_RECEIPT_INVALID") {
		t.Fatal("legacy raw wrapper would resend embedded private metadata", err)
	}
	if _, err := store.Pool.Exec(ctx, `UPDATE creative_entities SET revision=2 WHERE id=$1`, plain); err != nil {
		t.Fatal(err)
	}
	if err := check(plain, "真实正文🙂"); err == nil || !strings.Contains(err.Error(), "PERSONAL_CONTEXT_SOURCE_CHANGED") {
		t.Fatal("stale legacy preview accepted", err)
	}
}

func TestPersonalContextPGFullObjectPagesAndPersistedModelReceipts(t *testing.T) {
	a, store, p, project, create := productionFixture(t)
	ctx := context.Background()
	body := strings.Repeat("甲🙂乙𠮷", 1100) + "全文结尾真实标记"
	target := create(string(marshal(map[string]any{"format": "orafo-script-v1", "text": body, "chatSessions": []any{map[string]any{"text": "EMBEDDED_PRIVATE_CHAT_MUST_NOT_LEAK"}}, "studioUiState": "UI_STATE_MUST_NOT_LEAK"})))
	for i := 0; i < 9; i++ {
		create("其他对象")
	}
	_, run := personalTestTurn(t, a, p, "请完整读取这张卡的全部正文，保留原稿，不生成图片", project.ID, project.BranchID, target)
	for _, name := range []string{"current_objects_list", "current_object_read", "conversation_history_read"} {
		if !run.Scope.AllowsTool(name) {
			t.Fatal("new run missing actual registered tool", name)
		}
	}
	read := func(name string, args any) map[string]any {
		t.Helper()
		reply, err := a.executePersonalTool(ctx, run, personalContextCall(name, args))
		if err != nil {
			t.Fatal(name, err)
		}
		if strings.Contains(reply.Content, "MUST_NOT_LEAK") {
			t.Fatal("script envelope metadata leaked", reply.Content)
		}
		var value map[string]any
		if json.Unmarshal([]byte(reply.Content), &value) != nil {
			t.Fatal("incomplete tool receipt", reply.Content)
		}
		return value
	}
	listed := read("current_objects_list", map[string]any{"offset": 0, "limit": 20})
	if listed["total"].(float64) < 10 || len(listed["items"].([]any)) < 10 {
		t.Fatal("still limited to eight overview cards", listed)
	}
	first := read("current_object_read", map[string]any{"objectId": target, "expectedRevision": 1, "offset": 0, "limit": 4000})
	if first["content"].(map[string]any)["complete"] != false {
		t.Fatal(first)
	}
	last := read("current_object_read", map[string]any{"objectId": target, "expectedRevision": 1, "offset": 4000, "limit": 4000})
	content := last["content"].(map[string]any)
	if !strings.HasSuffix(content["text"].(string), "全文结尾真实标记") || content["complete"] != false || content["omittedBeforeCharacters"] != float64(4000) {
		t.Fatal("Unicode tail or coverage wrong", content)
	}
	read("current_project_read", map[string]any{})
	if _, err := a.executePersonalTool(ctx, run, personalContextCall("current_object_read", map[string]any{"objectId": target, "offset": 0, "limit": 10})); err == nil {
		t.Fatal("revision-free personal object read accepted")
	}
	foreign, err := store.CreateProject(ctx, p, "foreign project", "blank", "")
	if err != nil {
		t.Fatal(err)
	}
	foreignID := uuid.NewString()
	if _, err = store.Pool.Exec(ctx, `INSERT INTO creative_entities(id,workspace_id,project_id,branch_id,type,title,content) VALUES($1,$2,$3,$4,'note','private','FOREIGN_CONTENT')`, foreignID, p.WorkspaceID, foreign.ID, foreign.BranchID); err != nil {
		t.Fatal(err)
	}
	if _, err = a.executePersonalTool(ctx, run, personalContextCall("current_object_read", map[string]any{"objectId": foreignID, "expectedRevision": 1, "offset": 0, "limit": 10})); err == nil {
		t.Fatal("cross-project material read accepted")
	}
	var calls atomic.Int32
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var wire struct {
			Messages []gateway.Message `json:"messages"`
			Tools    []any             `json:"tools"`
		}
		if json.NewDecoder(r.Body).Decode(&wire) != nil {
			t.Error("bad wire request")
		}
		n := calls.Add(1)
		if n <= 2 {
			offset := 0
			if n == 2 {
				offset = 4000
			}
			call := personalContextCall("current_object_read", map[string]any{"objectId": target, "expectedRevision": 1, "offset": offset, "limit": 4000})
			json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "tool_calls": []gateway.ToolCall{call}}, "finish_reason": "tool_calls"}}, "usage": map[string]int{"prompt_tokens": 1, "completion_tokens": 1}})
			return
		}
		sawTail := false
		for _, m := range wire.Messages {
			if m.Role == "tool" && strings.Contains(m.Content, "全文结尾真实标记") {
				sawTail = true
			}
			if strings.Contains(m.Content, "MUST_NOT_LEAK") {
				t.Error("private wrapper entered provider wire")
			}
		}
		if !sawTail {
			t.Error("persisted original Unicode tail receipt absent from later model step")
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": "已读取正文两页；结构化文档与媒体未读，原稿保持。"}, "finish_reason": "stop"}}, "usage": map[string]int{"prompt_tokens": 1, "completion_tokens": 1}})
	}))
	defer mock.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: mock.URL + "/v1/chat/completions", Model: "personal-context-loopback-fixture", APIKey: "loopback-only", AllowHTTP: true}, Client: mock.Client()}
	finished := personalRunSteps(t, a, run)
	if calls.Load() != 3 || finished.State != Succeeded || len(finished.Result.ArtifactRefs) != 0 {
		t.Fatal("actual read/tool/answer loop failed", calls.Load(), finished.State)
	}
	var receipts int
	if err = store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1 AND status='succeeded' AND jsonb_array_length(result->'toolMessages')>0`, run.ID).Scan(&receipts); err != nil || receipts != 2 {
		t.Fatal("real tool receipts not persisted", receipts, err)
	}
	compiled, err := a.Repo.compilePersonal(ctx, run)
	if err != nil {
		t.Fatal(err)
	}
	messages := compiled.Messages
	tx, err := store.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.Repo.lockPersonalContextObjectSourcesTx(ctx, tx, run, messages, compiled.Sources); err != nil {
		tx.Rollback(ctx)
		t.Fatal("unchanged original pages denied", err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE creative_entities SET content='新版本',revision=revision+1 WHERE id=$1`, target); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Repo.personalProjectContextRead(ctx, run, "current_object_read", string(marshal(map[string]any{"objectId": target, "expectedRevision": 1, "offset": 4000, "limit": 100}))); err == nil || !strings.Contains(err.Error(), "SOURCE_REVISION_CONFLICT") {
		t.Fatal("mixed source versions across pages", err)
	}
	tx, err = store.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	err = a.Repo.lockPersonalContextObjectSourcesTx(ctx, tx, run, messages, compiled.Sources)
	tx.Rollback(ctx)
	if err == nil || !strings.Contains(err.Error(), "PERSONAL_CONTEXT_SOURCE_CHANGED") {
		t.Fatal("dispatch accepted stale persisted object pages", err)
	}
}

func TestPersonalContextPGHistoryPrefixUnicodeRolesAndWithdrawal(t *testing.T) {
	a, store, p, project, _ := productionFixture(t)
	ctx := context.Background()
	scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
	memory, err := store.CreatePersonalMemory(ctx, p, data.CreatePersonalMemory{ID: uuid.NewString(), MessageID: uuid.NewString(), Text: "曾经偏好秘密橙色"})
	if err != nil {
		t.Fatal(err)
	}
	userText := strings.Repeat("原话🙂𠮷", 700) + "原话结尾"
	c, old := personalTestTurn(t, a, p, userText, project.ID, project.BranchID, "")
	if _, err = a.Repo.Transition(ctx, old.ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	oldResult := gateway.Result{Text: "这是助手未确认建议，秘密橙色"}
	oldRender, err := a.Repo.compilePersonal(ctx, old)
	if err != nil {
		t.Fatal(err)
	}
	oldRender.PersonalMemorySources = map[string]int64{memory.ID: memory.Revision}
	RefreshRenderHash(&oldRender)
	if _, err = store.Pool.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render,result) VALUES($1,$2,1,'succeeded','{}',$3,$4)`, old.ID+"-step-0001", old.ID, marshal(oldRender), marshal(oldResult)); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE runtime_runs SET result=$2 WHERE id=$1`, old.ID, marshal(oldResult)); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Repo.Transition(ctx, old.ID, Succeeded, ""); err != nil {
		t.Fatal(err)
	}
	current, _, err := a.Repo.CreatePersonalTurn(ctx, scope, c.ID, PersonalMessageRequest{ID: uuid.NewString(), RunID: uuid.NewString(), Text: "继续原会话，旧建议尚未确认", ProjectID: project.ID, BranchID: project.BranchID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE personal_agent_turns SET created_at='2026-10-26T00:00:00Z' WHERE conversation_id=$1`, c.ID); err != nil {
		t.Fatal(err)
	}
	cursor, gotUser, assistantCursor := "", "", ""
	for i := 0; i < 10; i++ {
		value, err := a.Repo.personalContextHistoryRead(ctx, current, string(marshal(map[string]any{"cursor": cursor, "limit": 500})))
		if err != nil {
			t.Fatal(err)
		}
		entry := value["entry"].(map[string]any)
		if entry["runId"] != old.ID || entry["historyOrder"] != "1" || value["fixedHeadOrder"] != "1" {
			t.Fatal("history prefix or original identity changed", value)
		}
		if entry["role"] == "assistant" {
			assistantCursor = cursor
			if entry["classification"] != "assistant_suggestion_not_user_confirmation" || entry["content"].(map[string]any)["text"] != oldResult.Text {
				t.Fatal("suggestion became confirmation", value)
			}
			break
		}
		gotUser += entry["content"].(map[string]any)["text"].(string)
		cursor = value["nextCursor"].(string)
	}
	if gotUser != userText || assistantCursor == "" {
		t.Fatal("historical Unicode user statement was truncated", len([]rune(gotUser)), len([]rune(userText)))
	}
	index, err := a.Repo.personalContextHistoryIndex(ctx, current, []string{}, false)
	if err != nil || index["complete"] != false || index["olderCursor"] == nil {
		t.Fatal("missing honest history coverage", index, err)
	}
	oldReply, err := a.Repo.personalContextHistoryRead(ctx, current, string(marshal(map[string]any{"cursor": assistantCursor, "limit": 4000})))
	if err != nil {
		t.Fatal(err)
	}
	call := personalContextCall("conversation_history_read", map[string]any{"cursor": assistantCursor, "limit": 4000})
	if _, err = store.Pool.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render,result) VALUES($1,$2,1,'succeeded','{}','{}',$3)`, current.ID+"-step-0001", current.ID, marshal(gateway.Result{ToolCalls: []gateway.ToolCall{call}, ToolMessages: []gateway.Message{{Role: "tool", ToolCallID: call.ID, Content: string(marshal(oldReply))}}})); err != nil {
		t.Fatal(err)
	}
	if _, err = store.DeletePersonalMemory(ctx, p, memory.ID, data.DeletePersonalMemory{MessageID: uuid.NewString(), ExpectedRevision: memory.Revision}); err != nil {
		t.Fatal(err)
	}
	withdrawn, err := a.Repo.personalContextHistoryRead(ctx, current, string(marshal(map[string]any{"cursor": assistantCursor, "limit": 4000})))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(marshal(withdrawn)), oldResult.Text) || withdrawn["coverage"].(map[string]any)["withheld"] != "answer_memory_withdrawn_or_disabled" {
		t.Fatal("withdrawn answer reintroduced through history", withdrawn)
	}
	if _, err = a.Repo.compilePersonal(ctx, current); err == nil || !strings.Contains(err.Error(), "PERSONAL_MEMORY_REVOKED") {
		t.Fatal("in-flight history source was replayed after withdrawal", err)
	}
	forged := current
	copyBinding := *current.PersonalAgent
	forged.PersonalAgent = &copyBinding
	forged.PersonalAgent.ConversationID = uuid.NewString()
	if _, err = a.Repo.personalContextHistoryRead(ctx, forged, string(marshal(map[string]any{"cursor": "", "limit": 100}))); err == nil {
		t.Fatal("history locator changed conversation identity")
	}
}
