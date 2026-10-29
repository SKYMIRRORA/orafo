package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
)

// Opt-in normal-App fixture: actual cookie/session/API, isolated migrated PG,
// immutable member definitions, original private conversations and real tool
// adapters. Only the external text provider is a deterministic loopback server.
// The owned Activities driver is deliberately not presented as Temporal proof.
func TestMemberAgentBrowserFixturePG(t *testing.T) {
	dir := os.Getenv("ORAFO_MEMBER_AGENT_BROWSER_FIXTURE_DIR")
	if dir == "" {
		t.Skip("opt-in isolated member-agent normal-App browser fixture")
	}
	if os.Getenv("ORAFO_TEST_DATABASE_URL") == "" {
		t.Fatal("own isolated PostgreSQL URL required")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	ready, stop := filepath.Join(dir, "runtime.json"), filepath.Join(dir, "stop")
	if _, err := os.Stat(ready); err == nil {
		t.Fatal("existing owned fixture marker; inspect before restart", ready)
	}
	if _, err := os.Stat(stop); err == nil {
		t.Fatal("existing owned stop marker; use a fresh fixture directory", stop)
	}
	api, store := testAPI(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	write := func(name string, value any) error {
		raw, err := json.MarshalIndent(value, "", "  ")
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, name), append(raw, '\n'), 0600)
	}
	var calls atomic.Int32
	var wireMu sync.Mutex
	wires := []domain.Row{}
	workerErrors := []string{}
	supplier := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/chat/completions" {
			http.Error(w, "only loopback text allowed", 400)
			return
		}
		var req struct {
			Messages []gateway.Message `json:"messages"`
			Tools    []json.RawMessage `json:"tools"`
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			http.Error(w, "bad synthetic request", 400)
			return
		}
		persona, prompt, goal, hasTool, hasPriorReply := "", "", "", false, false
		for _, m := range req.Messages {
			if m.Role == "system" {
				prompt += m.Content + "\n"
			}
			if m.Role == "user" {
				goal = m.Content
			}
			if m.Role == "tool" && strings.Contains(m.Content, `"projects"`) {
				hasTool = true
			}
			if m.Role == "assistant" && strings.Contains(m.Content, "成员已读取项目目录") {
				hasPriorReply = true
			}
		}
		for _, id := range []string{"episode_writer", "director"} {
			if strings.Contains(prompt, "MEMBER_BROWSER_ROLE_"+id) {
				persona = id
			}
		}
		if persona == "" || strings.Contains(prompt, "你是 ORAFO 的个人创作智能体小拍") || strings.Contains(string(mustCreativeTeamBrowserJSON(t, req.Tools)), "personal_memory_search") {
			http.Error(w, "frozen member identity or privacy proof failed", 400)
			return
		}
		n := calls.Add(1)
		wireMu.Lock()
		wires = append(wires, domain.Row{"call": n, "personaId": persona, "promptMarker": "MEMBER_BROWSER_ROLE_" + persona, "actualFrozenPrompt": true, "toolObservation": hasTool, "priorReplyPresent": hasPriorReply, "goal": goal})
		err := write("wire-events.json", wires)
		wireMu.Unlock()
		if err != nil {
			http.Error(w, "cannot preserve evidence", 500)
			return
		}
		reply := domain.Row{"role": "assistant"}
		finish := "stop"
		if !hasTool {
			reply["tool_calls"] = []domain.Row{{"id": fmt.Sprintf("member-browser-read-%d", n), "type": "function", "function": domain.Row{"name": "project_list", "arguments": `{"query":""}`}}}
			finish = "tool_calls"
		} else {
			reply["content"] = "成员已读取项目目录，已按当前岗位继续处理。" + goal
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(domain.Row{"id": fmt.Sprintf("member-loopback-%d", n), "choices": []domain.Row{{"message": reply, "finish_reason": finish}}, "usage": domain.Row{"prompt_tokens": 20, "completion_tokens": 15}})
	}))
	defer supplier.Close()
	g := &gateway.Gateway{Text: gateway.Channel{Endpoint: supplier.URL + "/v1/chat/completions", Model: "member-loopback-fixture", APIKey: "fixture-only", AllowHTTP: true}, Client: supplier.Client()}
	svc := harness.NewService(store.Pool, nil, g)
	svc.SetAuthorize(func(r *http.Request) (string, string, error) {
		p, ok := Principal(r)
		if !ok {
			return "", "", domain.E("forbidden", "login required")
		}
		return p.WorkspaceID, p.UserID, nil
	})
	authorize := func(c context.Context, ws, actor, project string) error {
		return store.CheckProject(c, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	}
	svc.SetProjectAccess(authorize)
	svc.SetDramaDeveloperAuthorize(func(r *http.Request) error {
		s, ok := Session(r)
		if !ok || !s.Developer || s.Principal.TokenScope != "" {
			return domain.E("forbidden", "current developer cookie required")
		}
		return nil
	})
	api.Runtime = svc.Handler()
	api.DomainMethods = svc
	api.Gateway = g
	origin := "http://127.0.0.1:5421"
	api.AllowedOrigins[origin] = true
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "成员整链验收", "password": "member-browser-fixture-only"}, nil, "")
	session := asRow(t, setup, 201)
	cookies := setup.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatal("real browser cookie missing")
	}
	cookie := cookies[0]
	userID := domain.String(session["user"].(map[string]any), "id")
	workspaceID := domain.String(session["workspace"].(map[string]any), "id")
	api.developerUserIDs = map[string]bool{userID: true}
	session = asRow(t, request(api, "GET", "/api/v1/auth/session", nil, cookie, ""), 200)
	p := data.Principal{UserID: userID, WorkspaceID: workspaceID, Role: "owner"}
	project, err := store.CreateProject(ctx, p, "成员智能体真实链路", "blank", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, persona := range []string{"episode_writer", "director"} {
		entry, ok := creativeteam.PersonaByID(persona)
		if !ok {
			t.Fatal("member unavailable")
		}
		definition := entry.Definition
		definition.ProfessionalPrompt += "\nMEMBER_BROWSER_ROLE_" + persona
		definition.ConversationPolicy = &creativeteam.ConversationPolicy{ToolIDs: []string{"project_list", "current_project_read", "current_objects_list", "current_object_read", "conversation_history_read", "current_runs_read", "sandbox_report_read"}, MaxSteps: 6}
		saved, err := store.SaveCreativeTeamDocument(ctx, p, creativeteam.SaveInput{CommandID: domain.ID(), Kind: creativeteam.DefinitionKind, Key: persona, Document: mustCreativeTeamBrowserJSON(t, definition)})
		if err != nil {
			t.Fatal(err)
		}
		for _, action := range []string{"validate", "stage", "activate"} {
			receipt, err := store.ActCreativeTeamDocument(ctx, p, creativeteam.DefinitionKind, persona, creativeteam.ActionInput{CommandID: domain.ID(), Action: action, Revision: saved.Ref.Revision, Digest: saved.Ref.Digest})
			if err != nil || receipt.Report != nil && !receipt.Report.Executable {
				t.Fatal("publish actual member", err, receipt)
			}
		}
	}
	a := &harness.Activities{Repo: svc.Repo, Gateway: g, SpoolRoot: t.TempDir(), Authorize: authorize}
	a.DramaDeveloperAuthorize = func(c context.Context, ws, actor, project string) error {
		if ws != workspaceID || actor != userID {
			return &harness.RuntimeError{Code: "AUTH_REVOKED", Message: "isolated developer only"}
		}
		var role string
		err := store.Pool.QueryRow(c, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, ws, actor).Scan(&role)
		if err != nil || role != "owner" && role != "editor" {
			return &harness.RuntimeError{Code: "AUTH_REVOKED", Message: "membership revoked"}
		}
		return nil
	}
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			rows, err := store.Pool.Query(ctx, `SELECT id FROM runtime_runs WHERE state='queued' AND data->'personalAgent'->>'memberPersonaId'<>'' ORDER BY created_at`)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				wireMu.Lock()
				workerErrors = append(workerErrors, err.Error())
				wireMu.Unlock()
				continue
			}
			ids := []string{}
			for rows.Next() {
				var id string
				if rows.Scan(&id) == nil {
					ids = append(ids, id)
				}
			}
			rows.Close()
			for _, id := range ids {
				run, err := svc.Repo.Transition(ctx, id, harness.Running, "")
				if err != nil {
					continue
				}
				for step := 1; step <= run.Budget.MaxSteps; step++ {
					result, err := a.ExecuteStep(ctx, harness.StepInput{RunID: id, Step: step})
					if err != nil {
						wireMu.Lock()
						workerErrors = append(workerErrors, err.Error())
						wireMu.Unlock()
						break
					}
					if result.Outcome == "continue" {
						continue
					}
					state := harness.Failed
					if result.Outcome == "completed" {
						state = harness.Succeeded
					}
					if _, err = svc.Repo.Transition(ctx, id, state, result.Reason); err != nil {
						wireMu.Lock()
						workerErrors = append(workerErrors, err.Error())
						wireMu.Unlock()
					}
					break
				}
			}
		}
	}()
	defer func() { cancel(); <-workerDone }()
	listener, err := net.Listen("tcp", "127.0.0.1:18791")
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: api}
	go server.Serve(listener)
	defer server.Close()
	info := domain.Row{"api": "http://127.0.0.1:18791", "webOrigin": origin, "isolatedSchema": true, "schema": store.Pool.Config().ConnConfig.RuntimeParams["search_path"], "session": session, "userId": userID, "workspaceId": workspaceID, "projectId": project.ID, "branchId": project.BranchID, "personaId": "episode_writer", "otherPersonaId": "director", "cookie": domain.Row{"name": cookie.Name, "value": cookie.Value, "domain": "127.0.0.1", "path": "/", "httpOnly": true, "sameSite": "Lax"}, "promptMarker": "MEMBER_BROWSER_ROLE_episode_writer", "replyMarker": "成员已读取项目目录", "supplier": "deterministic-loopback-only", "driver": "real Activities without Temporal"}
	if err = write("fixture.json", info); err != nil {
		t.Fatal(err)
	}
	if err = write("runtime.json", info); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(ready)
	t.Log("member normal-App fixture ready", ready)
	deadline := time.Now().Add(25 * time.Minute)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(stop); err == nil {
			var browser struct {
				ConversationID string   `json:"conversationId"`
				RunIDs         []string `json:"runIds"`
				TurnIDs        []string `json:"turnIds"`
			}
			proofRaw, err := os.ReadFile(filepath.Join(dir, "browser-proof.json"))
			if err != nil || json.Unmarshal(proofRaw, &browser) != nil || len(browser.RunIDs) < 2 || len(browser.TurnIDs) != len(browser.RunIDs) {
				t.Fatal("browser did not preserve exact original identities", err)
			}
			joined := []domain.Row{}
			for index, id := range browser.RunIDs {
				run, err := svc.Repo.Get(ctx, id)
				if err != nil || run.PersonalAgent == nil || run.PersonalAgent.MemberDefinition == nil || run.PersonalAgent.MemberDefinition.DefinitionRef == nil || run.PersonalAgent.ConversationID != browser.ConversationID || run.PersonalAgent.MessageID != browser.TurnIDs[index] || run.Scope.ActorID != userID || run.Scope.WorkspaceID != workspaceID || run.State != harness.Succeeded || !strings.Contains(run.Result.Text, "成员已读取项目目录") {
					t.Fatal("browser Run not actual original successful member reply", err, id)
				}
				rows, err := store.Pool.Query(ctx, `SELECT step,status,render,result FROM runtime_attempts WHERE run_id=$1 ORDER BY step`, id)
				if err != nil {
					t.Fatal(err)
				}
				attemptProof := []domain.Row{}
				hasActualProjectRead := false
				for rows.Next() {
					var step int
					var status string
					var renderRaw, resultRaw []byte
					if err = rows.Scan(&step, &status, &renderRaw, &resultRaw); err != nil {
						rows.Close()
						t.Fatal(err)
					}
					var render harness.PromptRender
					var result gateway.Result
					if json.Unmarshal(renderRaw, &render) != nil || json.Unmarshal(resultRaw, &result) != nil {
						rows.Close()
						t.Fatal("stored attempt cannot be decoded")
					}
					promptMatch := strings.Contains(string(renderRaw), "MEMBER_BROWSER_ROLE_"+run.PersonalAgent.MemberPersonaID)
					if !promptMatch || status != "succeeded" {
						rows.Close()
						t.Fatal("browser actual wire lost frozen role or failed", id, step, status)
					}
					toolNames := []string{}
					for _, call := range result.ToolCalls {
						toolNames = append(toolNames, call.Function.Name)
						if call.Function.Name == "project_list" {
							for _, message := range result.ToolMessages {
								if message.ToolCallID == call.ID && strings.Contains(message.Content, project.ID) {
									hasActualProjectRead = true
								}
							}
						}
					}
					attemptProof = append(attemptProof, domain.Row{"step": step, "status": status, "promptRenderHash": render.Hash, "frozenPromptPresent": promptMatch, "toolCalls": toolNames, "toolMessages": result.ToolMessages, "providerRequestId": result.ProviderRequestID})
				}
				err = rows.Err()
				rows.Close()
				if err != nil || !hasActualProjectRead {
					t.Fatal("browser member reply lacked actual project tool observation", err, id)
				}
				joined = append(joined, domain.Row{"runId": id, "turnId": browser.TurnIDs[index], "conversationId": browser.ConversationID, "personaId": run.PersonalAgent.MemberPersonaID, "definitionRef": run.PersonalAgent.MemberDefinition.DefinitionRef, "state": run.State, "actualProjectRead": hasActualProjectRead, "reply": run.Result.Text, "attempts": attemptProof})
			}
			if err = write("backend-proof.json", joined); err != nil {
				t.Fatal(err)
			}
			var conversations, turns, runs, attempts, toolReceipts int
			err = store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM personal_agent_conversations WHERE persona_id<>''),(SELECT count(*) FROM personal_agent_turns),(SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM runtime_attempts WHERE jsonb_array_length(COALESCE(result->'toolMessages','[]'))>0)`).Scan(&conversations, &turns, &runs, &attempts, &toolReceipts)
			if err != nil {
				t.Fatal(err)
			}
			wireMu.Lock()
			errors := append([]string{}, workerErrors...)
			wireMu.Unlock()
			if err = write("final-counts.json", domain.Row{"conversations": conversations, "turns": turns, "runs": runs, "attempts": attempts, "toolReceipts": toolReceipts, "providerCalls": calls.Load(), "workerErrors": errors}); err != nil {
				t.Fatal(err)
			}
			if len(errors) > 0 {
				t.Fatal("actual member worker failed", errors)
			}
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatal("owned member fixture timed out")
}
