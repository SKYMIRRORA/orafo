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

// These are planning IDs, never canonical character entities, adopted media or
// observations. Only the scene identity is taken from the actual frozen read.
func directorBrowserScene(sceneID string) domain.Row {
	return domain.Row{"kind": "scene_design", "sceneId": sceneID, "scriptRefId": "script-source",
		"beats":            []any{domain.Row{"beatId": "offer-envelope", "actorId": "linqing", "objective": "请来客核对破损封口", "tactic": "将信封缓慢推到对方面前", "trigger": "看见封口破损", "reactionActorIds": []string{"visitor"}, "visibleEvidence": []string{"信封向来客移动", "来客伸出的手停住"}}},
		"layout":           domain.Row{"coordinateBasis": "planning", "entities": []any{domain.Row{"entityId": "linqing", "x": 0, "y": 0, "facing": "朝向桌对面的来客"}, domain.Row{"entityId": "visitor", "x": 2, "y": 0, "facing": "朝向林青与桌面信封"}}, "axisEndpoints": []string{"linqing", "visitor"}, "cameraRegions": []string{"table-south"}, "lightSources": []string{"东侧窗光，仅为规划"}},
		"events":           []any{domain.Row{"eventId": "envelope-transfer", "actorId": "linqing", "targetId": "visitor", "preconditions": []string{"两人隔桌相对，信封在林青手边"}, "effect": "信封停在来客面前，来客看清破损封口后停手", "afterEventIds": []string{}, "visibilityRequirements": []string{"信封移动与来客停手同时可见"}}},
		"knowledgeReveals": []any{}, "openDecisions": []string{}}
}
func directorBrowserCoverage(sceneRef string) domain.Row {
	return domain.Row{"kind": "coverage_plan", "sceneDesignRefId": sceneRef, "coverage": []any{domain.Row{"beatId": "offer-envelope", "primaryShotIds": []string{"envelope-two-shot"}, "backupShotIds": []string{}, "evidenceRequirement": "保持信封移动、破损封口和来客停手在同一连续空间", "reactionActorId": "visitor"}}, "screenDirectionExceptions": []any{}, "uncoveredBeatIds": []string{}, "openDecisions": []string{}}
}
func directorBrowserShotPlan(sceneRef, coverageRef string) domain.Row {
	return domain.Row{"kind": "shot_plan", "sceneDesignRefId": sceneRef, "coverageRefId": coverageRef, "shots": []any{domain.Row{"shotId": "envelope-two-shot", "beatIds": []string{"offer-envelope"}, "framing": "桌侧中景双人镜头，破损封口处于可辨范围", "cameraRegion": "table-south", "cameraPath": "固定机位，保护桌面对话轴线", "eventIds": []string{"envelope-transfer"}, "actorRequirements": []string{"林青以推信封的动作询问，来客伸手后停住"}, "mustBeVisible": []string{"信封的移动方向", "来客的手停在封口前"}, "plannedStartStateIds": []string{}, "plannedEndStateIds": []string{}, "dependencyBasis": "planned", "audioRoute": "voiceover", "capabilityRefId": "director-capabilities", "audioInputRefIds": []string{}, "timing": domain.Row{"rateNumerator": 24, "rateDenominator": 1, "startFrame": 0, "durationFrames": 144, "headHandleFrames": 0, "tailHandleFrames": 0}, "hardConstraints": []string{"只保留原剧本行动，不新增剧情事实"}, "softTargets": []string{"以停手留下短暂停顿"}, "forbiddenResults": []string{"把规划坐标或表演提案当实见证据"}, "executionBlockers": []string{"未生成或采用图像、视频与音频；真实素材和声音时长需另行准备"}}}, "impactTargets": []string{}, "openDecisions": []string{}}
}

func TestDramaDirectorBrowserPayloadSchemasAndPlanningOnlySemantics(t *testing.T) {
	scene := directorBrowserScene(domain.ID())
	coverage := directorBrowserCoverage("actual-scene-proposal")
	plan := directorBrowserShotPlan("actual-scene-proposal", "actual-coverage-proposal")
	for operation, payload := range map[string]domain.Row{"drama.scene.design.propose": scene, "drama.scene.coverage.propose": coverage, "drama.shots.plan.propose": plan} {
		if err := drama.ValidateArguments(operation, mustCreativeTeamBrowserJSON(t, domain.Row{"expectedInputDigest": strings.Repeat("a", 64), "payload": payload})); err != nil {
			t.Fatal(operation, err)
		}
	}
	var s data.DramaDirectorScene
	var c data.DramaDirectorCoverage
	var p data.DramaDirectorShotPlan
	json.Unmarshal(mustCreativeTeamBrowserJSON(t, scene), &s)
	json.Unmarshal(mustCreativeTeamBrowserJSON(t, coverage), &c)
	json.Unmarshal(mustCreativeTeamBrowserJSON(t, plan), &p)
	if err := data.ValidateDramaDirectorPlan(s, c, p); err != nil {
		t.Fatal(err)
	}
}

// Explicit opt-in. The browser is the only caller that prepares/admit/accepts a
// task. The fixture creates source/configuration only, then runs each original
// admitted task through actual Runtime tools, receipts and ProductionFinish.
func TestDramaDirectorBrowserFixturePG(t *testing.T) {
	dir := os.Getenv("ORAFO_DRAMA_DIRECTOR_BROWSER_FIXTURE_DIR")
	if dir == "" {
		t.Skip("opt-in isolated director browser fixture")
	}
	api, store := testAPI(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	ready, stop := filepath.Join(dir, "ready.json"), filepath.Join(dir, "stop")
	_ = os.Remove(ready)
	_ = os.Remove(stop)
	var calls atomic.Int32
	var wireMu sync.Mutex
	wires := []domain.Row{}
	supplier := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			http.Error(w, "unexpected non-text provider route", 400)
			return
		}
		var request struct {
			Messages []gateway.Message `json:"messages"`
		}
		if json.NewDecoder(r.Body).Decode(&request) != nil {
			http.Error(w, "invalid provider request", 400)
			return
		}
		taskType, digest, system := "", "", ""
		reads := map[string]domain.Row{}
		proposals := map[string]string{}
		capabilityRead := false
		for _, m := range request.Messages {
			if m.Role == "system" {
				system += m.Content + "\n"
			}
			var value domain.Row
			if json.Unmarshal([]byte(m.Content), &value) != nil {
				continue
			}
			if m.Role == "user" && domain.String(value, "inputDigest") != "" {
				taskType = domain.String(value, "taskType")
				digest = domain.String(value, "inputDigest")
			}
			if m.Role == "tool" {
				if id := domain.String(value, "scriptRefId"); id != "" {
					reads[id] = value
				}
				if domain.String(value, "capabilityRefId") == "director-capabilities" {
					capabilityRead = true
				}
				if id := domain.String(value, "proposalRefId"); id != "" {
					proposals[m.ToolCallID] = id
				}
			}
		}
		if taskType != "shot.plan" && taskType != "shot.revise" {
			http.Error(w, "fixture supports only explicit director text planning", 400)
			return
		}
		var raw []byte
		if err := store.Pool.QueryRow(ctx, `SELECT binding FROM drama_agent_task_bindings WHERE input_digest=$1`, digest).Scan(&raw); err != nil {
			http.Error(w, "original binding unavailable", 400)
			return
		}
		var binding harness.DramaTaskBinding
		if json.Unmarshal(raw, &binding) != nil || binding.CreativeTeam == nil || binding.CreativeTeam.Definition == nil || binding.CreativeTeam.DefinitionRef == nil || binding.RoleID != "director" || !strings.Contains(system, binding.CreativeTeam.Definition.ProfessionalPrompt) {
			http.Error(w, "original director definition not sent", 400)
			return
		}
		if binding.CreativeTeam.Definition.Limits["outputTokenLimit"] != 4000 || binding.CreativeTeam.Definition.Limits["deadlineMs"] != 600000 || binding.CreativeTeam.Definition.Limits["maxContextBytes"] != 131072 || binding.Limits["outputTokenLimit"] > 4000 || binding.Limits["deadlineMs"] > 600000 || binding.Limits["maxContextBytes"] > 131072 {
			http.Error(w, "default role caps were expanded", 400)
			return
		}
		reply := domain.Row{"role": "assistant", "content": ""}
		phase := "read_and_capabilities"
		tool := func(id, name string, args any) domain.Row {
			return domain.Row{"id": id, "type": "function", "function": domain.Row{"name": strings.ReplaceAll(name, ".", "_"), "arguments": string(mustCreativeTeamBrowserJSON(t, args))}}
		}
		if len(reads) == 0 || !capabilityRead {
			reply["tool_calls"] = []any{tool("director-read", "drama.script.revision.read", domain.Row{"inputRefId": "script-source"}), tool("director-capabilities-read", "drama.capabilities.read", domain.Row{"inputRefId": "director-capabilities", "requiredFeatureIds": []string{"planning.text"}})}
		} else {
			base := reads["script-source"]
			blocks, ok := base["blocks"].([]any)
			if !ok || len(blocks) == 0 {
				http.Error(w, "actual frozen script read required", 400)
				return
			}
			first, ok := blocks[0].(map[string]any)
			if !ok || domain.String(first, "sceneId") == "" {
				http.Error(w, "actual source scene required", 400)
				return
			}
			sceneRef, coverageRef, shotRef := proposals["director-scene-proposal"], proposals["director-coverage-proposal"], proposals["director-shot-proposal"]
			var operation, callID string
			var payload domain.Row
			switch {
			case sceneRef == "":
				phase = "scene_design"
				operation = "drama.scene.design.propose"
				callID = "director-scene-proposal"
				payload = directorBrowserScene(domain.String(first, "sceneId"))
			case coverageRef == "":
				phase = "coverage"
				operation = "drama.scene.coverage.propose"
				callID = "director-coverage-proposal"
				payload = directorBrowserCoverage(sceneRef)
			case shotRef == "":
				phase = "shot_plan"
				operation = "drama.shots.plan.propose"
				callID = "director-shot-proposal"
				payload = directorBrowserShotPlan(sceneRef, coverageRef)
			default:
				phase = "final"
				payload = directorBrowserShotPlan(sceneRef, coverageRef)
				reply["content"] = string(mustCreativeTeamBrowserJSON(t, domain.Row{"schemaVersion": 1, "taskType": taskType, "inputDigest": digest, "payload": payload, "unresolved": []string{}}))
			}
			if operation != "" {
				reply["tool_calls"] = []any{tool(callID, operation, domain.Row{"expectedInputDigest": digest, "payload": payload})}
			}
		}
		n := calls.Add(1)
		wireMu.Lock()
		wires = append(wires, domain.Row{"call": n, "taskId": binding.TaskID, "generation": binding.Generation, "definitionRef": binding.CreativeTeam.DefinitionRef, "inputDigest": digest, "phase": phase, "actualFrozenPromptConsumed": true, "actualProposalRefs": proposals, "scriptRead": len(reads) > 0, "capabilitiesRead": capabilityRead})
		e := os.WriteFile(filepath.Join(dir, "wire-events.json"), mustCreativeTeamBrowserJSON(t, wires), 0600)
		wireMu.Unlock()
		if e != nil {
			http.Error(w, "wire evidence unavailable", 500)
			return
		}
		finish := "stop"
		if reply["tool_calls"] != nil {
			finish = "tool_calls"
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(domain.Row{"id": fmt.Sprintf("director-loopback-%d", n), "choices": []any{domain.Row{"index": 0, "message": reply, "finish_reason": finish}}, "usage": domain.Row{"prompt_tokens": 20, "completion_tokens": 10}})
	}))
	defer supplier.Close()
	g := &gateway.Gateway{Text: gateway.Channel{Endpoint: supplier.URL + "/v1/chat/completions", Model: "director-loopback-fixture", APIKey: "synthetic-loopback-only", AllowHTTP: true}, Client: supplier.Client()}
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
		return domain.BriefInputSnapshot{BriefID: "director-browser-isolated", Revision: 1, Ready: true, Text: "仅原剧本的一场导演文字规划", Revisions: map[string]int64{"brief": 1}}, nil
	}
	svc.SetBriefLoader(loadBrief)
	a := &harness.Activities{Repo: svc.Repo, Gateway: g, SpoolRoot: t.TempDir()}
	a.Repo.LoadBrief = loadBrief
	a.Authorize = func(c context.Context, ws, actor, project string) error {
		return store.CheckProject(c, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	}
	svc.SetDramaDirectorAdopter(func(r *http.Request, p harness.ProductionPlan, artifact string) (data.DramaDirectorCandidate, error) {
		who, _ := Principal(r)
		return store.ReadDramaDirectorCandidate(r.Context(), who, p.Scope.ProjectID, p.ID, artifact)
	}, func(r *http.Request, p harness.ProductionPlan, artifact string, in data.DramaDirectorAdoptionRequest) (domain.Result, error) {
		who, _ := Principal(r)
		return store.AdoptDramaDirectorCandidate(r.Context(), who, p.Scope.ProjectID, p.ID, artifact, in)
	}, func(r *http.Request, p harness.ProductionPlan, artifact, command string) (domain.Result, error) {
		who, _ := Principal(r)
		return store.ReadDramaDirectorAdoption(r.Context(), who, p.Scope.ProjectID, p.ID, artifact, command)
	})
	api.Runtime = svc.Handler()
	api.DomainMethods = svc
	api.Gateway = g
	origin := os.Getenv("ORAFO_DRAMA_DIRECTOR_BROWSER_WEB_ORIGIN")
	if origin == "" {
		origin = "http://127.0.0.1:5287"
	}
	api.AllowedOrigins[origin] = true
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "导演普通创作者隔离验收", "password": "director-browser-local-password"}, nil, "")
	sessionBody := asRow(t, setup, 201)
	cookies := setup.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatal("expected one actual session cookie")
	}
	cookie := cookies[0]
	csrf := domain.String(sessionBody, "csrfToken")
	userID := domain.String(sessionBody["user"].(map[string]any), "id")
	workspace := domain.String(sessionBody["workspace"].(map[string]any), "id")
	principal := data.Principal{WorkspaceID: workspace, UserID: userID, Role: "owner"}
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
	definitions := map[string]creativeteam.Ref{}
	for _, role := range []string{"episode_writer", "director"} {
		persona, ok := creativeteam.PersonaByID(role)
		if !ok || !persona.Available {
			t.Fatal("actual role unavailable", role)
		}
		var saved creativeteam.CommandReceipt
		call("POST", "/api/v1/developer/creative-team/documents", creativeteam.SaveInput{CommandID: domain.ID(), Kind: creativeteam.DefinitionKind, Key: role, Document: mustCreativeTeamBrowserJSON(t, persona.Definition)}, 200, &saved)
		for _, action := range []string{"validate", "stage", "activate"} {
			var result creativeteam.CommandReceipt
			call("POST", "/api/v1/developer/creative-team/documents/definition/"+role+"/actions", creativeteam.ActionInput{CommandID: domain.ID(), Action: action, Revision: saved.Ref.Revision, Digest: saved.Ref.Digest}, 200, &result)
			if result.Report != nil && (!result.Report.Valid || !result.Report.Executable) {
				t.Fatal("default definition failed actual stage", role, action, result)
			}
		}
		definitions[role] = saved.Ref
	}
	api.developerUserIDs = map[string]bool{}
	call("GET", "/api/v1/auth/session", nil, 200, &sessionBody)
	if sessionBody["developer"] != false {
		t.Fatal("fixture browser must be an ordinary creator")
	}
	var project domain.Project
	call("POST", "/api/v1/projects", domain.Row{"name": "破损信封 · 导演文字规划", "kind": "blank", "description": "独立本地原流程；浏览器明确准备、批准和采用，未生成媒体"}, 201, &project)
	target, documentID, sceneID, heading, actionBlock, requirementID := domain.ID(), domain.ID(), domain.ID(), domain.ID(), domain.ID(), domain.ID()
	actionText := "林青将信封推到来客面前，来客伸手后停住，盯着破损封口。"
	exec := func(kind string, payload domain.Row, revisions map[string]int64) domain.Result {
		t.Helper()
		scope := []string{target}
		if kind == "entity.create" {
			scope = []string{}
		}
		result, err := store.Execute(ctx, principal, domain.Command{CommandID: domain.ID(), Type: kind, SchemaVersion: 1, WorkspaceID: workspace, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: userID}, Scope: domain.Scope{EntityIDs: scope}, ExpectedRevisions: revisions, Payload: mustCreativeTeamBrowserJSON(t, payload), CorrelationID: domain.ID()})
		if err != nil {
			t.Fatal(kind, err)
		}
		return result
	}
	exec("entity.create", domain.Row{"id": target, "type": "script", "title": "信封与停手", "content": "内景·书房·日\n" + actionText}, map[string]int64{})
	exec("script.initialize", domain.Row{"id": documentID, "entityId": target, "blocks": []domain.ScriptBlock{{ID: heading, Kind: "scene", Text: "内景·书房·日", SceneID: sceneID}, {ID: actionBlock, Kind: "action", Text: actionText, SceneID: sceneID}}, "scenes": []domain.ScriptScene{{ID: sceneID, HeadingBlockID: heading, Number: "01"}}}, map[string]int64{target: 1})
	exec("coverage.requirement.upsert", domain.Row{"id": documentID, "requirementId": requirementID, "text": "观众看清递信封与来客停手的连续动作", "blockId": actionBlock, "start": 0, "end": len([]rune(actionText))}, map[string]int64{documentID: 1})
	var policy harness.DramaPreparePolicy
	call("GET", "/api/v1/runtime/drama-agents/v1/prepare-policy?projectId="+project.ID+"&branchId="+project.BranchID+"&targetObjectId="+target+"&taskType=shot.plan", nil, 200, &policy)
	if policy.DefinitionRef == nil || *policy.DefinitionRef != definitions["director"] || policy.Limits["outputTokenLimit"] != 4000 || policy.Limits["deadlineMs"] != 600000 || policy.Limits["maxContextBytes"] != 131072 {
		t.Fatal("ordinary policy did not consume unchanged default caps", policy)
	}
	var runs int
	if err := store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs`).Scan(&runs); err != nil || runs != 0 || calls.Load() != 0 {
		t.Fatal("fixture pre-executed browser work", runs, calls.Load(), err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:8886")
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: api}
	go server.Serve(listener)
	defer server.Close()
	info := domain.Row{"api": "http://127.0.0.1:8886", "webOrigin": origin, "isolatedSchema": true, "supplier": "deterministic-loopback-only", "schema": store.Pool.Config().ConnConfig.RuntimeParams["search_path"], "session": sessionBody, "cookie": domain.Row{"name": cookie.Name, "value": cookie.Value, "domain": "127.0.0.1", "path": "/", "httpOnly": true, "sameSite": "Lax"}, "csrfToken": csrf, "projectId": project.ID, "branchId": project.BranchID, "targetObjectId": target, "scriptDocumentId": documentID, "sceneId": sceneID, "actionBlockId": actionBlock, "requirementId": requirementID, "taskType": "shot.plan", "roleId": "director", "definitions": definitions, "preparationPolicy": policy, "wireCount": calls.Load()}
	for _, name := range []string{"fixture.json", "ready.json"} {
		if err = os.WriteFile(filepath.Join(dir, name), mustCreativeTeamBrowserJSON(t, info), 0600); err != nil {
			t.Fatal(err)
		}
	}
	defer os.Remove(ready)
	t.Log("isolated director fixture ready", ready)
	jobs := []domain.Row{}
	deadline := time.Now().Add(20 * time.Minute)
	for time.Now().Before(deadline) {
		if _, err = os.Stat(stop); err == nil {
			if calls.Load() < 5 {
				t.Fatal("browser never completed the actual five-step director chain", calls.Load())
			}
			t.Log("director browser fixture stopped", calls.Load())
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
		for _, planID := range plans {
			tick, e := a.ProductionReconcile(ctx, harness.ProductionTickInput{PlanID: planID})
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
					result, stepErr := a.ExecuteStep(ctx, harness.StepInput{RunID: dispatch.RunID, Step: step})
					entry := domain.Row{"runId": dispatch.RunID, "taskId": dispatch.TaskID, "generation": dispatch.Generation, "step": step, "outcome": result.Outcome, "reason": result.Reason}
					if stepErr != nil {
						entry["error"] = stepErr.Error()
					}
					jobs = append(jobs, entry)
					if err = os.WriteFile(filepath.Join(dir, "runtime-events.json"), mustCreativeTeamBrowserJSON(t, jobs), 0600); err != nil {
						t.Fatal(err)
					}
					if stepErr != nil {
						t.Fatal("original director Runtime", stepErr)
					}
					if result.Outcome == "completed" {
						if _, e = a.Repo.Transition(ctx, dispatch.RunID, harness.Succeeded, ""); e != nil {
							t.Fatal(e)
						}
						if _, e = a.ProductionFinish(ctx, dispatch); e != nil {
							t.Fatal(e)
						}
						completed = true
						break
					}
					if result.Outcome != "continue" {
						t.Fatal("director Runtime did not continue", result)
					}
				}
				if !completed {
					t.Fatal("director original Run exhausted its approved budget")
				}
			}
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatal("director browser fixture timeout")
}
