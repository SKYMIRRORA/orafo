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

// Only source and an available definition are seeded. The ordinary browser
// imports, verifies, grants model-input permission and previews knowledge before
// explicitly preparing/admitting its original task. No source body is preseeded.
func TestDramaKnowledgeBrowserFixturePG(t *testing.T) {
	dir := os.Getenv("ORAFO_DRAMA_KNOWLEDGE_BROWSER_FIXTURE_DIR")
	if dir == "" {
		t.Skip("opt-in isolated project knowledge browser fixture")
	}
	api, store := testAPI(t)
	ctx := context.Background()
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	ready, stop := filepath.Join(dir, "ready.json"), filepath.Join(dir, "stop")
	_ = os.Remove(ready)
	_ = os.Remove(stop)
	const canary = "KNOWLEDGE_BROWSER_CANARY_20261025"
	const memoryCanary = "KNOWLEDGE_FIXTURE_INDEPENDENT_MEMORY_20261025"
	const projectTitle = "工作室知识 · 原许可验证"
	const scriptTitle = "信封与停手 · 固定知识"
	const goal = "tone；请用本次明确选用的原创知识写一段可拍动作，保留信封与停手。"
	var calls atomic.Int32
	var mu sync.Mutex
	wires := []domain.Row{}
	supplier := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			http.Error(w, "unexpected non-text route", 400)
			return
		}
		var request struct {
			Messages []gateway.Message `json:"messages"`
		}
		if json.NewDecoder(r.Body).Decode(&request) != nil {
			http.Error(w, "invalid request", 400)
			return
		}
		digest := ""
		knowledgeSeen := false
		memorySeen := false
		var read map[string]any
		for _, m := range request.Messages {
			if strings.Contains(m.Content, canary) {
				knowledgeSeen = true
			}
			if strings.Contains(m.Content, memoryCanary) {
				memorySeen = true
			}
			var value map[string]any
			if json.Unmarshal([]byte(m.Content), &value) != nil {
				continue
			}
			if m.Role == "user" && value["taskType"] == "episode.draft" {
				digest, _ = value["inputDigest"].(string)
			}
			if m.Role == "tool" && value["scriptRefId"] == "script-source" {
				read = value
			}
		}
		var raw []byte
		if err := store.Pool.QueryRow(ctx, `SELECT binding FROM drama_agent_task_bindings WHERE input_digest=$1`, digest).Scan(&raw); err != nil {
			http.Error(w, "no actual original binding", 400)
			return
		}
		var binding harness.DramaTaskBinding
		if json.Unmarshal(raw, &binding) != nil || binding.RoleID != "episode_writer" || len(binding.KnowledgeSelections) != 1 || binding.KnowledgeSelections[0].Inherited || len(binding.MemorySelections) != 1 || binding.MemorySelections[0].Inherited || binding.CreativeTeam == nil || binding.CreativeTeam.Definition == nil || binding.CreativeTeam.Definition.KnowledgePolicy.Mode != "confirmed_workspace" || binding.CreativeTeam.Definition.MemoryPolicy.Mode != "confirmed_project" || !knowledgeSeen || !memorySeen {
			http.Error(w, "actual fixed knowledge not sent", 400)
			return
		}
		reply := domain.Row{"role": "assistant", "content": ""}
		phase := "actual-source-read"
		if read == nil {
			reply["tool_calls"] = []any{domain.Row{"id": "knowledge-writer-source", "type": "function", "function": domain.Row{"name": "drama_script_revision_read", "arguments": `{"inputRefId":"script-source"}`}}}
		} else {
			blocks, ok := read["blocks"].([]any)
			if !ok || len(blocks) == 0 {
				http.Error(w, "missing actual source", 400)
				return
			}
			var original map[string]any
			for _, block := range blocks {
				v, _ := block.(map[string]any)
				if v["kind"] == "action" {
					original = v
					break
				}
			}
			if original == nil {
				http.Error(w, "missing actual action block", 400)
				return
			}
			next := map[string]any{}
			for key, value := range original {
				next[key] = value
			}
			next["blockId"] = "knowledge-draft-action"
			next["text"] = canary + "。林青掀起信封，盯住破损的封口。她伸出的手停在桌边。"
			payload := domain.Row{"episodeId": "knowledge-ep-1", "baseRefId": "script-source", "mode": "create", "blocks": []any{next}, "patches": []any{}, "sceneIntents": []any{domain.Row{"sceneId": next["sceneId"], "objective": "用查看封口和停手表达发现", "turningBeatId": "knowledge-visible-action", "visibleEvidence": []string{"破损封口与停手"}}}, "stateChanges": []any{}, "adaptationAdditions": []any{}, "impactTargets": []string{}, "unresolved": []string{}}
			reply["content"] = string(mustCreativeTeamBrowserJSON(t, domain.Row{"schemaVersion": 1, "taskType": "episode.draft", "inputDigest": digest, "payload": payload, "unresolved": []string{}}))
			phase = "final-candidate"
		}
		n := calls.Add(1)
		mu.Lock()
		wires = append(wires, domain.Row{"call": n, "taskId": binding.TaskID, "generation": binding.Generation, "inputDigest": digest, "knowledgeSelections": binding.KnowledgeSelections, "actualKnowledgeInRequest": knowledgeSeen, "memorySelections": binding.MemorySelections, "actualMemoryInRequest": memorySeen, "phase": phase})
		err := os.WriteFile(filepath.Join(dir, "wire-events.json"), mustCreativeTeamBrowserJSON(t, wires), 0600)
		mu.Unlock()
		if err != nil {
			http.Error(w, "wire evidence unavailable", 500)
			return
		}
		finish := "stop"
		if read == nil {
			finish = "tool_calls"
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(domain.Row{"id": fmt.Sprintf("knowledge-loopback-%d", n), "choices": []any{domain.Row{"index": 0, "message": reply, "finish_reason": finish}}, "usage": domain.Row{"prompt_tokens": 20, "completion_tokens": 10}})
	}))
	defer supplier.Close()
	g := &gateway.Gateway{Text: gateway.Channel{Endpoint: supplier.URL + "/v1/chat/completions", Model: "project-knowledge-loopback-only", APIKey: "synthetic-loopback-only", AllowHTTP: true}, Client: supplier.Client()}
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
	loadBrief := func(context.Context, harness.Scope) (domain.BriefInputSnapshot, error) {
		return domain.BriefInputSnapshot{BriefID: "knowledge-browser-isolated", Revision: 1, Ready: true, Text: "原任务固定知识验证", Revisions: map[string]int64{"brief": 1}}, nil
	}
	svc.SetBriefLoader(loadBrief)
	a := &harness.Activities{Repo: svc.Repo, Gateway: g, SpoolRoot: t.TempDir()}
	a.Repo.LoadBrief = loadBrief
	a.Authorize = func(c context.Context, ws, actor, project string) error {
		return store.CheckProject(c, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	}
	api.Runtime = svc.Handler()
	api.DomainMethods = svc
	api.Gateway = g
	origin := os.Getenv("ORAFO_DRAMA_KNOWLEDGE_BROWSER_WEB_ORIGIN")
	if origin == "" {
		origin = "http://127.0.0.1:5287"
	}
	api.AllowedOrigins[origin] = true
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "固定知识隔离作者", "password": "knowledge-browser-local-only-password"}, nil, "")
	session := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := domain.String(session, "csrfToken")
	user := session["user"].(map[string]any)
	userID := domain.String(user, "id")
	ws := domain.String(session["workspace"].(map[string]any), "id")
	principal := data.Principal{WorkspaceID: ws, UserID: userID, Role: "owner"}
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
	api.developerUserIDs = map[string]bool{userID: true}
	persona, _ := creativeteam.PersonaByID("episode_writer")
	definition := persona.Definition
	definition.KnowledgePolicy = creativeteam.RetrievalPolicy{Mode: "confirmed_workspace", MaxEntries: 3, MaxCharacters: 12000}
	definition.MemoryPolicy = creativeteam.RetrievalPolicy{Mode: "confirmed_project", MaxEntries: 20, MaxCharacters: 8000}
	var saved creativeteam.CommandReceipt
	call("POST", "/api/v1/developer/creative-team/documents", creativeteam.SaveInput{CommandID: domain.ID(), Kind: creativeteam.DefinitionKind, Key: "episode_writer", ExpectedRevision: 0, Document: mustCreativeTeamBrowserJSON(t, definition)}, 200, &saved)
	for _, action := range []string{"validate", "stage", "activate"} {
		var result creativeteam.CommandReceipt
		call("POST", "/api/v1/developer/creative-team/documents/definition/episode_writer/actions", creativeteam.ActionInput{CommandID: domain.ID(), Action: action, Revision: saved.Ref.Revision, Digest: saved.Ref.Digest, ExpectedActivationRevision: 0}, 200, &result)
		if result.Report != nil && (!result.Report.Valid || !result.Report.Executable) || action == "activate" && !result.Enabled {
			t.Fatal("default knowledge definition rejected", action, result)
		}
	}
	api.developerUserIDs = map[string]bool{}
	call("GET", "/api/v1/auth/session", nil, 200, &session)
	if session["developer"] != false {
		t.Fatal("browser fixture must be ordinary creator")
	}
	var project domain.Project
	call("POST", "/api/v1/projects", domain.Row{"name": projectTitle, "kind": "blank", "description": "普通作者自己建立、确认并选用制作经验；仅本地供应商回环"}, 201, &project)
	target, docID, scene, heading, action := domain.ID(), domain.ID(), domain.ID(), domain.ID(), domain.ID()
	exec := func(kind string, body domain.Row, scope []string, expected map[string]int64) {
		t.Helper()
		_, err := store.Execute(ctx, principal, domain.Command{CommandID: domain.ID(), CorrelationID: domain.ID(), Type: kind, SchemaVersion: 1, WorkspaceID: ws, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: userID}, Scope: domain.Scope{EntityIDs: scope}, ExpectedRevisions: expected, Payload: mustCreativeTeamBrowserJSON(t, body)})
		if err != nil {
			t.Fatal(kind, err)
		}
	}
	exec("entity.create", domain.Row{"id": target, "type": "script", "title": scriptTitle, "content": "林青把信封放回桌边，手停了一下。"}, nil, nil)
	exec("script.initialize", domain.Row{"id": docID, "entityId": target, "blocks": []domain.ScriptBlock{{ID: heading, Kind: "scene", Text: "内景·书房·日", SceneID: scene}, {ID: action, Kind: "action", Text: "林青把信封放回桌边，手停了一下。", SceneID: scene}}, "scenes": []domain.ScriptScene{{ID: scene, HeadingBlockID: heading, Number: "01"}}}, []string{target}, map[string]int64{target: 1})
	var runs, memories int
	if err := store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_memories)`).Scan(&runs, &memories); err != nil || runs != 0 || memories != 0 || calls.Load() != 0 {
		t.Fatal("fixture preseeded user knowledge or execution", runs, memories, calls.Load(), err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:8886")
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: api}
	go server.Serve(listener)
	defer server.Close()
	info := domain.Row{"api": "http://127.0.0.1:8886", "webOrigin": origin, "isolatedSchema": true, "supplier": "deterministic-loopback-only", "schema": store.Pool.Config().ConnConfig.RuntimeParams["search_path"], "session": session, "cookie": domain.Row{"name": cookie.Name, "value": cookie.Value, "domain": "127.0.0.1", "path": "/", "httpOnly": true, "sameSite": "Lax"}, "csrfToken": csrf, "projectId": project.ID, "projectTitle": projectTitle, "branchId": project.BranchID, "targetObjectId": target, "scriptDocumentId": docID, "scriptTitle": scriptTitle, "taskType": "episode.draft", "roleId": "episode_writer", "knowledgeCanary": canary, "knowledgePredicate": "tone", "goal": goal, "definitionRef": saved.Ref, "wireCount": calls.Load()}
	now := time.Now().UTC()
	info["knowledgeInput"] = data.KnowledgeMemeInput{ID: domain.ID(), Title: "原创表演知识 · 停手与证据", Summary: canary + "。先看到证据，再用可见动作表达人物判断。", ObservedAt: now.Add(-time.Hour).Format(time.RFC3339Nano), ExpiresAt: now.Add(23 * time.Hour).Format(time.RFC3339Nano), Tags: []string{"tone", "原创试验"}, Mechanism: "用停手动作承接角色看见封口后的心理变化", Characters: []string{"谨慎的林青"}, Uses: []string{"信封场景的动作改写"}, Pitfalls: []string{"不能把创作参考当成故事既定事实"}, Sources: []data.MemeSource{{Title: "本次作者原创资料", URL: "https://example.test/original-knowledge-not-fetched"}}}
	info["permissionBasis"] = "这是本次作者原创资料，明确允许当前模型输入；不声明改编或对外发布许可。"
	info["permissionValidUntil"] = now.Add(time.Hour).Format(time.RFC3339Nano)
	info["memoryPredicate"] = "tone"
	info["memoryCanary"] = memoryCanary
	info["memoryValue"] = memoryCanary + "。人物看到证据后先停顿，再行动。"
	for _, name := range []string{"fixture.json", "ready.json"} {
		if err = os.WriteFile(filepath.Join(dir, name), mustCreativeTeamBrowserJSON(t, info), 0600); err != nil {
			t.Fatal(err)
		}
	}
	defer os.Remove(ready)
	t.Log("knowledge browser fixture ready", ready)
	deadline := time.Now().Add(20 * time.Minute)
	events := []domain.Row{}
	for time.Now().Before(deadline) {
		if _, err = os.Stat(stop); err == nil {
			if calls.Load() != 2 {
				t.Fatal("expected exactly original two writer steps", calls.Load())
			}
			return
		}
		rows, e := store.Pool.Query(ctx, `SELECT id FROM production_plans WHERE spec->'domainProfile'->>'kind'='drama-agents-v1' ORDER BY created_at`)
		if e != nil {
			t.Fatal(e)
		}
		plans := []string{}
		for rows.Next() {
			var id string
			if e = rows.Scan(&id); e != nil {
				rows.Close()
				t.Fatal(e)
			}
			plans = append(plans, id)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			t.Fatal(e)
		}
		for _, plan := range plans {
			tick, e := a.ProductionReconcile(ctx, harness.ProductionTickInput{PlanID: plan})
			if e != nil {
				continue
			}
			for _, dispatch := range tick.Dispatch {
				if _, e = a.Repo.Transition(ctx, dispatch.RunID, harness.Running, ""); e != nil {
					t.Fatal(e)
				}
				run, e := a.Repo.Get(ctx, dispatch.RunID)
				if e != nil {
					t.Fatal(e)
				}
				completed := false
				for step := 1; step <= run.Budget.MaxSteps; step++ {
					result, e := a.ExecuteStep(ctx, harness.StepInput{RunID: run.ID, Step: step})
					events = append(events, domain.Row{"runId": run.ID, "taskId": dispatch.TaskID, "generation": dispatch.Generation, "step": step, "outcome": result.Outcome, "reason": result.Reason})
					_ = os.WriteFile(filepath.Join(dir, "runtime-events.json"), mustCreativeTeamBrowserJSON(t, events), 0600)
					if e != nil {
						t.Fatal(e)
					}
					if result.Outcome == "completed" {
						completed = true
						break
					}
					if result.Outcome != "continue" {
						t.Fatal("actual knowledge Runtime stopped", result)
					}
				}
				if !completed {
					t.Fatal("original knowledge task did not finish")
				}
				if _, e = a.Repo.Transition(ctx, run.ID, harness.Succeeded, ""); e != nil {
					t.Fatal(e)
				}
				if _, e = a.ProductionFinish(ctx, dispatch); e != nil {
					t.Fatal(e)
				}
			}
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatal("knowledge browser fixture timed out")
}
