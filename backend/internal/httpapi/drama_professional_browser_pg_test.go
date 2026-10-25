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
	"orafo/internal/drama"
	"orafo/internal/gateway"
	"orafo/internal/harness"
)

// Opt-in isolated browser fixture. The HTTP, PostgreSQL, configuration, source
// reads, submissions and original Runtime are real; only the provider is local.
func TestDramaProfessionalBrowserFixturePG(t *testing.T) {
	dir := os.Getenv("ORAFO_PROFESSIONAL_BROWSER_FIXTURE_DIR")
	if dir == "" {
		t.Skip("opt-in isolated professional agent browser fixture")
	}
	api, store := testAPI(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	ready, stop := filepath.Join(dir, "ready.json"), filepath.Join(dir, "stop")
	if _, err := os.Stat(ready); err == nil {
		t.Fatal("fixture ready marker already exists")
	}
	if _, err := os.Stat(stop); err == nil {
		t.Fatal("fixture stop marker already exists")
	}
	write := func(name string, value any) error {
		raw, err := json.MarshalIndent(value, "", "  ")
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, name), append(raw, '\n'), 0600)
	}
	var payloads map[string]json.RawMessage
	raw, err := os.ReadFile(filepath.Join("..", "drama", "testdata", "professional_payloads.json"))
	if err != nil || json.Unmarshal(raw, &payloads) != nil {
		t.Fatal("load reviewed professional fixture payloads", err)
	}
	var wireCalls atomic.Int32
	var developerGranted atomic.Bool
	developerGranted.Store(true)
	var evidenceMu sync.Mutex
	wires := []domain.Row{}
	supplier := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" {
			http.Error(w, "only local text completion", 400)
			return
		}
		var input struct {
			Messages []gateway.Message `json:"messages"`
		}
		if json.NewDecoder(r.Body).Decode(&input) != nil {
			http.Error(w, "invalid local completion", 400)
			return
		}
		var inputDigest, taskType, readReceipt, proposal, system string
		observedTools := []domain.Row{}
		for _, message := range input.Messages {
			if message.Role == "system" {
				system += message.Content + "\n"
			}
			var value map[string]any
			if json.Unmarshal([]byte(message.Content), &value) != nil {
				continue
			}
			if message.Role == "user" {
				taskType, _ = value["taskType"].(string)
				inputDigest, _ = value["inputDigest"].(string)
			}
			if message.Role == "tool" {
				observedTools = append(observedTools, domain.Row(value))
				if coverage, ok := value["coverage"].(map[string]any); ok && value["inputRefId"] == "professional-source" {
					readReceipt, _ = coverage["readReceiptId"].(string)
				}
				if id, ok := value["proposalRefId"].(string); ok {
					proposal = id
				}
			}
		}
		definition, ok := drama.ProfessionalTask(taskType)
		if !ok {
			http.Error(w, "missing actual professional task", 400)
			return
		}
		var bindingRaw []byte
		if err := store.Pool.QueryRow(ctx, `SELECT binding FROM drama_agent_task_bindings WHERE input_digest=$1`, inputDigest).Scan(&bindingRaw); err != nil {
			http.Error(w, "missing actual binding", 400)
			return
		}
		var binding harness.DramaTaskBinding
		if json.Unmarshal(bindingRaw, &binding) != nil || binding.CreativeTeam == nil || binding.CreativeTeam.Definition == nil || binding.CreativeTeam.DefinitionRef == nil || !strings.Contains(system, binding.CreativeTeam.Definition.ProfessionalPrompt) {
			http.Error(w, "frozen professional prompt missing", 400)
			return
		}
		phase := "read"
		reply := map[string]any{"role": "assistant", "content": ""}
		tool := func(name string, args any) {
			raw, _ := json.Marshal(args)
			reply["tool_calls"] = []any{map[string]any{"id": fmt.Sprintf("fixture-%s-%d", name, wireCalls.Load()+1), "type": "function", "function": map[string]any{"name": name, "arguments": string(raw)}}}
		}
		if readReceipt == "" {
			tool("drama_professional_input_read", domain.Row{"inputRefId": "professional-source"})
		} else if proposal == "" {
			phase = "submit"
			var payload map[string]any
			if json.Unmarshal(payloads[definition.RoleID], &payload) != nil {
				http.Error(w, "missing typed local payload", 400)
				return
			}
			payload["evidence"] = domain.Row{"sourceRefIds": []string{"professional-source"}, "readReceiptIds": []string{readReceipt}}
			tool(strings.ReplaceAll("drama.professional."+definition.RoleID+".submit", ".", "_"), domain.Row{"expectedInputDigest": inputDigest, "payload": payload, "replacesProposalId": nil})
		} else {
			phase = "final"
			var submitted json.RawMessage
			if err := store.Pool.QueryRow(ctx, `SELECT payload FROM drama_agent_proposals WHERE id=$1 AND task_id=$2 AND generation=$3 AND operation_id=$4 AND input_digest=$5`, proposal, binding.TaskID, binding.Generation, "drama.professional."+definition.RoleID+".submit", inputDigest).Scan(&submitted); err != nil {
				http.Error(w, "actual submitted payload missing", 400)
				return
			}
			result, _ := json.Marshal(drama.RoleResult{SchemaVersion: 1, TaskType: taskType, InputDigest: inputDigest, Payload: submitted, Unresolved: []string{}})
			reply["content"] = string(result)
		}
		n := wireCalls.Add(1)
		evidenceMu.Lock()
		wires = append(wires, domain.Row{"call": n, "phase": phase, "taskType": taskType, "taskId": binding.TaskID, "generation": binding.Generation, "inputDigest": inputDigest, "definitionRef": binding.CreativeTeam.DefinitionRef, "readReceiptId": readReceipt, "proposalId": proposal, "consumedFrozenProfessionalPrompt": true})
		err := write("wire-events.json", wires)
		if err == nil {
			err = write("observed-tools.json", observedTools)
		}
		evidenceMu.Unlock()
		if err != nil {
			http.Error(w, "evidence write failed", 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(domain.Row{"id": fmt.Sprintf("professional-local-%d", n), "choices": []any{domain.Row{"index": 0, "message": reply, "finish_reason": "stop"}}, "usage": domain.Row{"prompt_tokens": 20, "completion_tokens": 10}})
	}))
	defer supplier.Close()
	g := &gateway.Gateway{Text: gateway.Channel{Endpoint: supplier.URL + "/v1/chat/completions", Model: "professional-browser-loopback", APIKey: "synthetic-loopback-only", AllowHTTP: true}, Client: supplier.Client()}
	svc := harness.NewService(store.Pool, nil, g)
	svc.SetAuthorize(func(r *http.Request) (string, string, error) {
		p, ok := Principal(r)
		if !ok {
			return "", "", domain.E("forbidden", "login required")
		}
		return p.WorkspaceID, p.UserID, nil
	})
	svc.SetProjectAccess(func(c context.Context, ws, actor, project string) error {
		return store.CheckProject(c, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	})
	svc.SetDramaDeveloperAuthorize(func(r *http.Request) error {
		session, ok := Session(r)
		if !ok || !session.Developer {
			return domain.E("forbidden", "current developer grant required")
		}
		return nil
	})
	loadBrief := func(context.Context, harness.Scope) (domain.BriefInputSnapshot, error) {
		return domain.BriefInputSnapshot{BriefID: "professional-browser-fixture", Revision: 1, Ready: true, Text: "隔离专业岗位文字验收", Revisions: map[string]int64{"brief": 1}}, nil
	}
	svc.SetBriefLoader(loadBrief)
	activities := &harness.Activities{Repo: svc.Repo, Gateway: g, SpoolRoot: t.TempDir()}
	activities.Repo.LoadBrief = loadBrief
	activities.Authorize = func(c context.Context, ws, actor, project string) error {
		return store.CheckProject(c, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	}
	activities.DramaDeveloperAuthorize = func(c context.Context, ws, actor, project string) error {
		if !developerGranted.Load() {
			return domain.E("forbidden", "current isolated developer grant required")
		}
		return store.CheckProject(c, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	}
	api.Runtime, api.DomainMethods, api.Gateway = svc.Handler(), svc, g
	origin := "http://127.0.0.1:5299"
	api.AllowedOrigins[origin] = true
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "专业智能体隔离验收", "password": "professional-browser-isolated-only"}, nil, "")
	session := asRow(t, setup, http.StatusCreated)
	cookies := setup.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatal("missing isolated session cookie")
	}
	cookie := cookies[0]
	userID := domain.String(session["user"].(map[string]any), "id")
	api.developerUserIDs = map[string]bool{userID: true}
	session = asRow(t, request(api, "GET", "/api/v1/auth/session", nil, cookie, ""), http.StatusOK)
	csrf := domain.String(session, "csrfToken")
	call := func(method, path string, body any, want int, out any) {
		t.Helper()
		response := request(api, method, path, body, cookie, csrf)
		if response.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, response.Code, response.Body.String())
		}
		if out != nil {
			if err := json.Unmarshal(response.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	var project domain.Project
	call("POST", "/api/v1/projects", domain.Row{"name": "专业岗位真实来源", "kind": "blank", "description": "隔离本地回环；不生成媒体、不采用"}, http.StatusCreated, &project)
	principal := data.Principal{UserID: userID, WorkspaceID: domain.String(session["workspace"].(map[string]any), "id"), Role: "owner"}
	target := domain.ID()
	payload, _ := json.Marshal(domain.Row{"id": target, "type": "note", "title": "钥匙交接的原始资料", "content": "林青将旧钥匙交给阿南，说明它来自仓库门卫。阿南核对钥匙编号后锁上文件柜。"})
	if _, err := store.Execute(ctx, principal, domain.Command{CommandID: domain.ID(), Type: "entity.create", SchemaVersion: 1, WorkspaceID: principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: userID}, Scope: domain.Scope{}, ExpectedRevisions: map[string]int64{}, Payload: payload, CorrelationID: domain.ID()}); err != nil {
		t.Fatal(err)
	}
	for _, personaID := range []string{"producer", "colorist"} {
		persona, ok := creativeteam.PersonaByID(personaID)
		if !ok {
			t.Fatal("professional persona missing", personaID)
		}
		definition := persona.Definition
		definition.ProfessionalPrompt += "\nPROFESSIONAL_BROWSER_FROZEN_" + personaID
		body, _ := json.Marshal(definition)
		var saved creativeteam.CommandReceipt
		call("POST", "/api/v1/developer/creative-team/documents", creativeteam.SaveInput{CommandID: domain.ID(), Kind: creativeteam.DefinitionKind, Key: personaID, Document: body}, http.StatusOK, &saved)
		for _, action := range []string{"validate", "stage", "activate"} {
			var result creativeteam.CommandReceipt
			call("POST", "/api/v1/developer/creative-team/documents/definition/"+personaID+"/actions", creativeteam.ActionInput{CommandID: domain.ID(), Action: action, Revision: saved.Ref.Revision, Digest: saved.Ref.Digest}, http.StatusOK, &result)
			if action == "activate" && !result.Enabled {
				t.Fatal("actual activation missing", personaID)
			}
		}
	}
	revoked := New(store, api.Assets)
	revoked.Runtime, revoked.DomainMethods, revoked.Gateway = svc.Handler(), svc, g
	revoked.developerUserIDs = map[string]bool{}
	revoked.AllowedOrigins[origin] = true
	var active atomic.Pointer[Server]
	active.Store(api)
	controlToken := domain.ID()
	counts := func() (domain.Row, error) {
		var plans, runs, attempts, prepares, commands, artifacts, reads, proposals int64
		err := store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM production_plans),(SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM drama_agent_prepares),(SELECT count(*) FROM drama_agent_commands),(SELECT count(*) FROM production_artifacts),(SELECT count(*) FROM drama_agent_tool_calls WHERE operation_id='drama.professional.input.read' AND status='succeeded'),(SELECT count(*) FROM drama_agent_proposals WHERE operation_id LIKE 'drama.professional.%.submit')`).Scan(&plans, &runs, &attempts, &prepares, &commands, &artifacts, &reads, &proposals)
		return domain.Row{"plans": plans, "runs": runs, "attempts": attempts, "prepares": prepares, "commands": commands, "artifacts": artifacts, "reads": reads, "proposals": proposals, "wireCalls": wireCalls.Load(), "developer": active.Load() == api}, err
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/__professional-fixture/") {
			if r.Header.Get("X-Fixture-Control") != controlToken {
				http.Error(w, "fixture control denied", 403)
				return
			}
			switch r.URL.Path {
			case "/__professional-fixture/state":
				if r.Method != "GET" {
					http.Error(w, "GET required", 405)
					return
				}
			case "/__professional-fixture/revoke":
				if r.Method != "POST" {
					http.Error(w, "POST required", 405)
					return
				}
				active.Store(revoked)
				developerGranted.Store(false)
			default:
				http.NotFound(w, r)
				return
			}
			value, err := counts()
			if err != nil {
				http.Error(w, "isolated counts unavailable", 500)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(value)
			return
		}
		active.Load().ServeHTTP(w, r)
	})
	listener, err := net.Listen("tcp", "127.0.0.1:8897")
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: handler}
	go server.Serve(listener)
	defer server.Close()
	workerErrors := make(chan error, 1)
	go func() {
		seen := map[string]bool{}
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			rows, err := store.Pool.Query(ctx, `SELECT id FROM production_plans ORDER BY created_at,id`)
			if err != nil {
				workerErrors <- err
				return
			}
			ids := []string{}
			for rows.Next() {
				var id string
				if err = rows.Scan(&id); err != nil {
					break
				}
				ids = append(ids, id)
			}
			rows.Close()
			if err != nil {
				workerErrors <- err
				return
			}
			for _, planID := range ids {
				if seen[planID] {
					continue
				}
				seen[planID] = true
				tick, err := activities.ProductionReconcile(ctx, harness.ProductionTickInput{PlanID: planID})
				if err != nil || len(tick.Dispatch) != 1 {
					workerErrors <- fmt.Errorf("actual reconcile dispatch: %v count=%d", err, len(tick.Dispatch))
					return
				}
				dispatch := tick.Dispatch[0]
				if _, err = activities.Repo.Transition(ctx, dispatch.RunID, harness.Running, ""); err != nil {
					workerErrors <- err
					return
				}
				completed := false
				for step := 1; step <= 3; step++ {
					result, stepErr := activities.ExecuteStep(ctx, harness.StepInput{RunID: dispatch.RunID, Step: step})
					if stepErr != nil {
						workerErrors <- stepErr
						return
					}
					if result.Outcome == "completed" {
						completed = true
						break
					}
					if result.Outcome != "continue" {
						workerErrors <- fmt.Errorf("actual professional step outcome: %s %s", result.Outcome, result.Reason)
						return
					}
				}
				if !completed {
					workerErrors <- fmt.Errorf("professional read/submit/final did not complete")
					return
				}
				if _, err = activities.Repo.Transition(ctx, dispatch.RunID, harness.Succeeded, ""); err != nil {
					workerErrors <- err
					return
				}
				if _, err = activities.ProductionFinish(ctx, dispatch); err != nil {
					workerErrors <- err
					return
				}
			}
		}
	}()
	info := domain.Row{"api": "http://127.0.0.1:8897", "webOrigin": origin, "isolatedSchema": true, "schema": store.Pool.Config().ConnConfig.RuntimeParams["search_path"], "supplier": "deterministic-loopback-only", "session": session, "cookie": domain.Row{"name": cookie.Name, "value": cookie.Value, "domain": "127.0.0.1", "path": "/", "httpOnly": true, "sameSite": "Lax"}, "controlToken": controlToken, "projectId": project.ID, "branchId": project.BranchID, "targetObjectId": target, "personaId": "producer"}
	if err = write("fixture.json", info); err != nil {
		t.Fatal(err)
	}
	if err = write("ready.json", domain.Row{"api": info["api"], "isolatedSchema": true}); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(ready)
	t.Log("isolated professional browser fixture ready", ready)
	deadline := time.NewTimer(25 * time.Minute)
	defer deadline.Stop()
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case err := <-workerErrors:
			_ = write("worker-error.json", domain.Row{"error": err.Error()})
			t.Fatal(err)
		case <-deadline.C:
			t.Fatal("professional browser fixture timed out")
		case <-ticker.C:
			if _, err := os.Stat(stop); err == nil {
				value, err := counts()
				if err != nil {
					t.Fatal(err)
				}
				if err := write("final-counts.json", value); err != nil {
					t.Fatal(err)
				}
				cancel()
				t.Log("isolated professional browser fixture completed", "wireCalls", wireCalls.Load())
				return
			}
		}
	}
}
