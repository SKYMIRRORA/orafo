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
	"orafo/internal/creativeteam"
	"orafo/internal/gateway"
)

func memberFrozenTestRun() Run {
	d := creativeTeamTestDefinition("episode_writer", "frozen-member-prompt")
	d.ConversationPolicy = &creativeteam.ConversationPolicy{ToolIDs: []string{"project_list", "conversation_history_read"}, MaxSteps: 3}
	ref := creativeteam.Ref{Kind: creativeteam.DefinitionKind, ID: d.PersonaID, Revision: 1, Digest: creativeteam.Digest(marshal(d))}
	return Run{Budget: Budget{MaxSteps: 3, MaxOutputTokens: 4000, MaxDurationSeconds: 900}, Scope: Scope{AllowedTools: []string{"project_list", "conversation_history_read"}}, PersonalAgent: &PersonalAgentBindingV1{SchemaVersion: 1, LoopPolicyVersion: 1, MemberPersonaID: d.PersonaID, MemberDefinition: &creativeteam.RuntimeBinding{Definition: &d, DefinitionRef: &ref}}}
}

func TestMemberBindingCannotExpandToolsMemoryOrReplacePrompt(t *testing.T) {
	run := memberFrozenTestRun()
	if _, err := memberBindingPolicy(run); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*Run){
		"unknown schema": func(r *Run) { r.PersonalAgent.SchemaVersion = 2 },
		"private memory": func(r *Run) { r.PersonalAgent.UseMemories = true },
		"unknown tool":   func(r *Run) { r.Scope.AllowedTools = append(r.Scope.AllowedTools, "shell") },
		"extra steps":    func(r *Run) { r.Budget.MaxSteps = 6 },
		"generation":     func(r *Run) { r.Scope.AllowGeneration = true },
		"changed prompt": func(r *Run) { r.PersonalAgent.MemberDefinition.Definition.ProfessionalPrompt = "replacement" },
		"other persona":  func(r *Run) { r.PersonalAgent.MemberPersonaID = "director" },
	} {
		t.Run(name, func(t *testing.T) {
			r := memberFrozenTestRun()
			mutate(&r)
			if _, err := memberBindingPolicy(r); err == nil {
				t.Fatal("unsafe member binding accepted")
			}
		})
	}
	public := string(marshal(publicRuntimeValue(run)))
	if strings.Contains(public, "frozen-member-prompt") || strings.Contains(public, `"memberDefinition"`) || !strings.Contains(public, `"memberDefinitionRef"`) || !strings.Contains(public, `"memberPolicy"`) {
		t.Fatal("member runtime projection leaked/missed configuration", public)
	}
}

func TestMemberHTTPRequiresDeveloperBeforeStorage(t *testing.T) {
	s := NewService(nil, nil, nil)
	s.SetAuthorize(func(*http.Request) (string, string, error) { return uuid.NewString(), uuid.NewString(), nil })
	for _, request := range []struct {
		method, path string
		body         any
	}{
		{"GET", "/personal/conversations?personaId=episode_writer", nil},
		{"POST", "/personal/conversations", map[string]any{"id": uuid.NewString(), "personaId": "episode_writer"}},
	} {
		w := personalHTTP(t, s, request.method, request.path, request.body, "")
		if w.Code != 403 {
			t.Fatalf("developer gate failed before nil database: %d %s", w.Code, w.Body.String())
		}
	}
	for _, query := range []string{"personaId=shell", "personaId=episode_writer&personaId=director", "personaId="} {
		w := personalHTTP(t, s, "GET", "/personal/conversations?"+query, nil, "")
		if w.Code != 400 {
			t.Fatalf("invalid member query accepted %d", w.Code)
		}
	}
}

func TestMemberConversationPGDurableRoleHistoryAndOriginalID(t *testing.T) {
	a, store, p, _, _ := productionFixture(t)
	ctx := context.Background()
	d := creativeTeamTestDefinition("episode_writer", "MEMBER_V1_SOURCE write with verifiable scene details")
	d.ConversationPolicy = &creativeteam.ConversationPolicy{ToolIDs: []string{"project_list", "conversation_history_read"}, MaxSteps: 3}
	v1 := creativeTeamTestPublish(t, store, p, d, 0, 0)
	a.DramaDeveloperAuthorize = professionalSyntheticDeveloper(p)
	svc := personalTestService(t, a, p)
	svc.SetDramaDeveloperAuthorize(func(*http.Request) error { return nil })
	scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
	cid := uuid.NewString()
	w := personalHTTP(t, svc, "POST", "/personal/conversations", map[string]any{"id": cid, "personaId": "episode_writer"}, "")
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w = personalHTTP(t, svc, "POST", "/personal/conversations", map[string]any{"id": cid, "personaId": "director"}, ""); w.Code != 409 {
		t.Fatal("same identity changed persona", w.Code, w.Body.String())
	}
	if _, _, err := a.Repo.CreatePersonalConversation(ctx, scope, uuid.NewString(), "OTHER_PRIVATE_CHAT"); err != nil {
		t.Fatal(err)
	}
	ordinary, err := a.Repo.PersonalConversationsPage(ctx, scope, "", 30)
	if err != nil || len(ordinary.Conversations) != 1 || ordinary.Conversations[0].PersonaID != "" {
		t.Fatal("ordinary list leaked member", err, ordinary)
	}
	memberScope := scope
	memberScope.conversationPersonaID = "episode_writer"
	page, err := a.Repo.PersonalConversationsPage(ctx, memberScope, "", 30)
	if err != nil || len(page.Conversations) != 1 || page.Conversations[0].ID != cid || page.MemberConversationsVersion != 1 || page.PersonaID != "episode_writer" {
		t.Fatal("member list did not isolate/echo", err, page)
	}
	if _, _, err = a.Repo.CreatePersonalConversation(ctx, scope, uuid.NewString(), "second-member-thread", "episode_writer"); err != nil {
		t.Fatal(err)
	}
	window, err := a.Repo.PersonalConversationsPage(ctx, memberScope, "", 1)
	if err != nil || window.NextCursor == "" {
		t.Fatal("member pagination lacks frozen cursor", err, window)
	}
	if _, err = a.Repo.PersonalConversationsPage(ctx, scope, window.NextCursor, 1); err == nil {
		t.Fatal("member cursor reused in personal list")
	}
	otherScope := scope
	otherScope.conversationPersonaID = "director"
	if _, err = a.Repo.PersonalConversationsPage(ctx, otherScope, window.NextCursor, 1); err == nil {
		t.Fatal("member cursor reused across personas")
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE personal_agent_conversations SET persona_id='director' WHERE id=$1`, cid); err == nil {
		t.Fatal("immutable persona changed in database")
	}
	if _, _, err = a.Repo.CreatePersonalTurn(ctx, scope, cid, PersonalMessageRequest{ID: uuid.NewString(), RunID: uuid.NewString(), Text: "read private memories", UseMemories: boolPointer(true)}); err == nil {
		t.Fatal("member read personal memory")
	}
	var calls atomic.Int32
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []gateway.Message `json:"messages"`
			Tools    []json.RawMessage `json:"tools"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		n := calls.Add(1)
		raw := string(marshal(req))
		if !strings.Contains(raw, "MEMBER_V1_SOURCE") || strings.Contains(raw, "OTHER_PRIVATE_CHAT") || strings.Contains(raw, "你是 ORAFO 的个人创作智能体小拍") || strings.Contains(raw, "personal_memory_search") {
			t.Error("wrong identity/private scope in actual wire", raw)
		}
		if n == 3 && !strings.Contains(raw, "FIRST_MEMBER_REPLY") {
			t.Error("second turn lost server history")
		}
		w.Header().Set("Content-Type", "application/json")
		if n == 1 {
			w.Write([]byte(`{"choices":[{"message":{"role":"assistant","tool_calls":[{"id":"member-list","type":"function","function":{"name":"project_list","arguments":"{\"query\":\"\"}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":10,"completion_tokens":10}}`))
			return
		}
		if n == 2 && !strings.Contains(raw, "member-list") {
			t.Error("persisted tool observation missing")
		}
		w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"FIRST_MEMBER_REPLY"},"finish_reason":"stop"}],"usage":{"prompt_tokens":12,"completion_tokens":10}}`))
	}))
	defer mock.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: mock.URL, Model: "synthetic-member", APIKey: "fixture-only", AllowHTTP: true}, Client: mock.Client()}
	in := PersonalMessageRequest{ID: uuid.NewString(), RunID: uuid.NewString(), Text: "帮我看看有哪些项目", UseMemories: boolPointer(false)}
	run, created, err := a.Repo.CreatePersonalTurn(ctx, scope, cid, in)
	if err != nil || !created || *run.PersonalAgent.MemberDefinition.DefinitionRef != v1 {
		t.Fatal("member definition not frozen", err, run)
	}
	d.ProfessionalPrompt = "MEMBER_V2_CHANGED"
	creativeTeamTestPublish(t, store, p, d, 1, 1)
	run = personalRunSteps(t, a, run)
	if run.State != Succeeded || calls.Load() != 2 {
		t.Fatal("member loop did not perform actual read", run.State, calls.Load())
	}
	if original, replay, err := a.Repo.CreatePersonalTurn(ctx, scope, cid, in); err != nil || replay || original.ID != run.ID {
		t.Fatal("original ID recovery replaced run", err)
	}
	// The next turn deliberately uses the active v1 again in this fixture so the
	// actual model request can prove both pinned identity and previous reply.
	d.ProfessionalPrompt = "MEMBER_V1_SOURCE write with verifiable scene details"
	creativeTeamTestPublish(t, store, p, d, 2, 2)
	in2 := PersonalMessageRequest{ID: uuid.NewString(), RunID: uuid.NewString(), Text: "继续说刚才的项目", UseMemories: boolPointer(false)}
	next, _, err := a.Repo.CreatePersonalTurn(ctx, scope, cid, in2)
	if err != nil {
		t.Fatal(err)
	}
	personalRunSteps(t, a, next)
	repo := NewRepository(store.Pool)
	detail, err := repo.PersonalTurnsPage(ctx, scope, cid, "", 50)
	if err != nil || len(detail.Turns) != 2 || detail.Conversation.PersonaID != "episode_writer" {
		t.Fatal("server reload lost member history", err, detail)
	}
	if calls.Load() != 3 {
		t.Fatal("unexpected model dispatch count", calls.Load())
	}
	var runs, turns int
	if err = store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs WHERE session_id=$1`, cid).Scan(&runs); err != nil {
		t.Fatal(err)
	}
	if err = store.Pool.QueryRow(ctx, `SELECT count(*) FROM personal_agent_turns WHERE conversation_id=$1`, cid).Scan(&turns); err != nil || runs != 2 || turns != 2 {
		t.Fatal("original replay duplicated history", err, runs, turns)
	}
	svc.SetDramaDeveloperAuthorize(func(*http.Request) error { return personalError("AUTH_REVOKED", "revoked") })
	for _, path := range []string{"/personal/conversations/" + cid, "/runs/" + run.ID, "/personal/conversations?personaId=episode_writer"} {
		if w := personalHTTP(t, svc, "GET", path, nil, ""); w.Code != 403 {
			t.Fatal("revoked developer read private member", path, w.Code, w.Body.String())
		}
	}
}

func TestMemberConversationPGDisableAndDeveloperRevokeDuringMeterWait(t *testing.T) {
	for _, revoke := range []string{"config", "developer"} {
		t.Run(revoke, func(t *testing.T) {
			a, store, p, _, _ := productionFixture(t)
			ctx := context.Background()
			var calls atomic.Int32
			mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); http.Error(w, "must never dispatch", 500) }))
			defer mock.Close()
			a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: mock.URL, Model: "synthetic-member", APIKey: "fixture-only", AllowHTTP: true}, Client: mock.Client()}
			ref := creativeTeamTestPublish(t, store, p, creativeTeamTestDefinition("episode_writer", "ROLE_FROZEN"), 0, 0)
			a.DramaDeveloperAuthorize = professionalSyntheticDeveloper(p)
			scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
			c, _, err := a.Repo.CreatePersonalConversation(ctx, scope, uuid.NewString(), "成员", "episode_writer")
			if err != nil {
				t.Fatal(err)
			}
			run, _, err := a.Repo.CreatePersonalTurn(ctx, scope, c.ID, PersonalMessageRequest{ID: uuid.NewString(), RunID: uuid.NewString(), Text: "讨论故事"})
			if err != nil {
				t.Fatal(err)
			}
			a.Meter = &councilRevokingMeter{revoke: func() {
				if revoke == "developer" {
					a.DramaDeveloperAuthorize = func(context.Context, string, string, string) error { return personalError("AUTH_REVOKED", "revoked") }
					return
				}
				_, err := store.ActCreativeTeamDocument(ctx, p, creativeteam.DefinitionKind, "episode_writer", creativeteam.ActionInput{CommandID: uuid.NewString(), Action: "disable", Revision: ref.Revision, Digest: ref.Digest, ExpectedActivationRevision: 1})
				if err != nil {
					t.Fatal(err)
				}
			}}
			if _, err = a.Repo.Transition(ctx, run.ID, Running, ""); err != nil {
				t.Fatal(err)
			}
			result, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
			if err != nil || result.Outcome != "failed" || calls.Load() != 0 {
				t.Fatal("revocation reached provider", err, result, calls.Load())
			}
			attempt, err := a.Repo.Attempt(ctx, run.ID+"-step-0001")
			if err != nil || attempt.Error == nil || attempt.Error.Certainty != "not_dispatched" {
				t.Fatal("no precise not-dispatched receipt", err, attempt)
			}
		})
	}
}

func boolPointer(v bool) *bool { return &v }

func TestMemberConversationPGUnknownRecoveryOnlyOriginalIdentity(t *testing.T) {
	a, store, p, _, _ := productionFixture(t)
	ctx := context.Background()
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		connection, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		connection.Close()
	}))
	defer provider.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL, Model: "synthetic-member", APIKey: "fixture-only", AllowHTTP: true}, Client: provider.Client()}
	a.DramaDeveloperAuthorize = professionalSyntheticDeveloper(p)
	ref := creativeTeamTestPublish(t, store, p, creativeTeamTestDefinition("episode_writer", "original unknown role prompt"), 0, 0)
	scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
	c, _, err := a.Repo.CreatePersonalConversation(ctx, scope, uuid.NewString(), "unknown", "episode_writer")
	if err != nil {
		t.Fatal(err)
	}
	in := PersonalMessageRequest{ID: uuid.NewString(), RunID: uuid.NewString(), Text: "讨论故事"}
	run, _, err := a.Repo.CreatePersonalTurn(ctx, scope, c.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.Repo.Transition(ctx, run.ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		result, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
		if err != nil || result.Outcome != "unknown_outcome" || calls.Load() != 1 {
			t.Fatal("unknown original was dispatched again", err, result, calls.Load())
		}
	}
	_, err = store.ActCreativeTeamDocument(ctx, p, creativeteam.DefinitionKind, "episode_writer", creativeteam.ActionInput{CommandID: uuid.NewString(), Action: "disable", Revision: ref.Revision, Digest: ref.Digest, ExpectedActivationRevision: 1})
	if err != nil {
		t.Fatal(err)
	}
	svc := personalTestService(t, a, p)
	svc.SetDramaDeveloperAuthorize(func(*http.Request) error { return nil })
	for _, path := range []string{"/personal/conversations/" + c.ID, "/personal/conversations/" + c.ID + "/turns/" + in.ID, "/runs/" + run.ID} {
		w := personalHTTP(t, svc, "GET", path, nil, "")
		if w.Code != 200 || !strings.Contains(w.Body.String(), run.ID) {
			t.Fatal("original unknown unavailable after stop", w.Code, w.Body.String())
		}
	}
	if original, created, err := a.Repo.CreatePersonalTurn(ctx, scope, c.ID, in); err != nil || created || original.ID != run.ID {
		t.Fatal("original receipt lost after stop", err)
	}
	if calls.Load() != 1 {
		t.Fatal("read recovery created new dispatch")
	}
}

func TestMemberConversationPGSourceChangeBlocksInheritedRead(t *testing.T) {
	a, store, p, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("ORIGINAL_MEMBER_SOURCE")
	d := creativeTeamTestDefinition("episode_writer", "Read only the chosen project source.")
	d.ConversationPolicy = &creativeteam.ConversationPolicy{ToolIDs: []string{"current_object_read"}, MaxSteps: 3}
	creativeTeamTestPublish(t, store, p, d, 0, 0)
	a.DramaDeveloperAuthorize = professionalSyntheticDeveloper(p)
	scope := Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID}
	c, _, err := a.Repo.CreatePersonalConversation(ctx, scope, uuid.NewString(), "source", "episode_writer")
	if err != nil {
		t.Fatal(err)
	}
	run, _, err := a.Repo.CreatePersonalTurn(ctx, scope, c.ID, PersonalMessageRequest{ID: uuid.NewString(), RunID: uuid.NewString(), Text: "读取当前项目正文", ProjectID: project.ID, BranchID: project.BranchID})
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		call := personalContextCall("current_object_read", map[string]any{"objectId": target, "expectedRevision": 1, "offset": 0, "limit": 4000})
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "tool_calls": []gateway.ToolCall{call}}, "finish_reason": "tool_calls"}}, "usage": map[string]int{"prompt_tokens": 1, "completion_tokens": 1}})
	}))
	defer provider.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL, Model: "synthetic-member", APIKey: "fixture-only", AllowHTTP: true}, Client: provider.Client()}
	if _, err = a.Repo.Transition(ctx, run.ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	first, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || first.Outcome != "continue" || calls.Load() != 1 {
		t.Fatal("member source tool not executed", err, first)
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE creative_entities SET content='CHANGED_MEMBER_SOURCE',revision=revision+1 WHERE id=$1`, target); err != nil {
		t.Fatal(err)
	}
	second, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 2})
	if err != nil || second.Outcome != "blocked" || !strings.Contains(second.Reason, "PERSONAL_CONTEXT_SOURCE_CHANGED") || calls.Load() != 1 {
		t.Fatal("stale member source resent", err, second, calls.Load())
	}
}
