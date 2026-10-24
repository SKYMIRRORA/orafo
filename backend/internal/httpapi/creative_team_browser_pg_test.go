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

// Opt-in isolated real HTTP/PG/Runtime fixture. Configuration, task admission,
// reads and candidates use their actual implementations. Only the external
// provider is replaced with a deterministic loopback server, with no env keys.
func TestCreativeTeamBrowserFixturePG(t *testing.T) {
	dir := os.Getenv("ORAFO_CREATIVE_TEAM_BROWSER_FIXTURE_DIR")
	if dir == "" {
		t.Skip("opt-in isolated creative-team browser fixture")
	}
	api, store := testAPI(t)
	ctx := context.Background()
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
		var digest string
		var system string
		reads := map[string]map[string]any{}
		for _, m := range request.Messages {
			if m.Role == "system" {
				system += m.Content + "\n"
			}
			var v map[string]any
			if json.Unmarshal([]byte(m.Content), &v) != nil {
				continue
			}
			if m.Role == "user" && v["taskType"] == "episode.draft" {
				digest, _ = v["inputDigest"].(string)
			}
			if m.Role == "tool" {
				if id, ok := v["scriptRefId"].(string); ok {
					reads[id] = v
				}
			}
		}
		var raw []byte
		if err := store.Pool.QueryRow(ctx, `SELECT binding FROM drama_agent_task_bindings WHERE input_digest=$1`, digest).Scan(&raw); err != nil {
			http.Error(w, "missing original binding", 400)
			return
		}
		var binding harness.DramaTaskBinding
		if json.Unmarshal(raw, &binding) != nil || binding.CreativeTeam == nil || binding.CreativeTeam.Definition == nil || binding.CreativeTeam.DefinitionRef == nil {
			http.Error(w, "missing frozen professional definition", 400)
			return
		}
		revision := binding.CreativeTeam.DefinitionRef.Revision
		marker := fmt.Sprintf("CREATIVE_TEAM_BROWSER_V%d", revision)
		if !strings.Contains(system, binding.CreativeTeam.Definition.ProfessionalPrompt) || !strings.Contains(system, marker) || revision == 1 && strings.Contains(system, "CREATIVE_TEAM_BROWSER_V2") {
			http.Error(w, "wire did not consume the original frozen definition", 400)
			return
		}
		n := calls.Add(1)
		wireMu.Lock()
		wires = append(wires, domain.Row{"call": n, "taskId": binding.TaskID, "generation": binding.Generation, "definitionRef": binding.CreativeTeam.DefinitionRef, "inputDigest": digest, "professionalPrompt": binding.CreativeTeam.Definition.ProfessionalPrompt, "promptMarker": marker, "actualSystemContainsFrozenPrompt": true, "phase": map[bool]string{true: "read", false: "final"}[len(reads) == 0]})
		wireRaw, _ := json.MarshalIndent(wires, "", "  ")
		err := os.WriteFile(filepath.Join(dir, "wire-events.json"), wireRaw, 0600)
		wireMu.Unlock()
		if err != nil {
			http.Error(w, "wire evidence unavailable", 500)
			return
		}
		reply := map[string]any{"role": "assistant"}
		if len(reads) == 0 {
			tools := []any{}
			for _, resource := range binding.Resources {
				if resource.Kind == "script" || resource.Kind == "entity" {
					args, _ := json.Marshal(map[string]any{"inputRefId": resource.InputRefID})
					tools = append(tools, map[string]any{"id": "read-" + resource.InputRefID, "type": "function", "function": map[string]any{"name": "drama_script_revision_read", "arguments": string(args)}})
				}
			}
			reply["tool_calls"] = tools
			reply["content"] = ""
		} else {
			base := reads["script-source"]
			blocks, ok := base["blocks"].([]any)
			if !ok || len(blocks) == 0 {
				http.Error(w, "missing actual source read", 400)
				return
			}
			original, ok := blocks[0].(map[string]any)
			if !ok {
				http.Error(w, "invalid source block", 400)
				return
			}
			next := map[string]any{}
			for k, v := range original {
				next[k] = v
			}
			next["text"] = "林青掀起信封，盯住破损的封口。她伸出的手停在桌边。"
			payload := map[string]any{"episodeId": "ep-1", "baseRefId": "script-source", "mode": "create", "blocks": []any{next}, "patches": []any{}, "sceneIntents": []any{map[string]any{"sceneId": next["sceneId"], "objective": "用查看封口和停手表达发现", "turningBeatId": "visible-discovery", "visibleEvidence": []string{"破损封口与停手"}}}, "stateChanges": []any{}, "adaptationAdditions": []any{}, "impactTargets": []string{}, "unresolved": []string{}}
			result, _ := json.Marshal(map[string]any{"schemaVersion": 1, "taskType": "episode.draft", "inputDigest": digest, "payload": payload, "unresolved": []string{}})
			reply["content"] = string(result)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"id": fmt.Sprintf("creative-team-local-%d", n), "choices": []any{map[string]any{"index": 0, "message": reply, "finish_reason": "stop"}}, "usage": map[string]any{"prompt_tokens": 20, "completion_tokens": 10}})
	}))
	defer supplier.Close()
	g := &gateway.Gateway{Text: gateway.Channel{Endpoint: supplier.URL + "/v1/chat/completions", Model: "creative-team-loopback-fixture", APIKey: "synthetic-loopback-only", AllowHTTP: true}, Client: supplier.Client()}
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
		return domain.BriefInputSnapshot{BriefID: "creative-team-browser-fixture", Revision: 1, Ready: true, Text: "独立隔离验收", Revisions: map[string]int64{"brief": 1}}, nil
	}
	svc.SetBriefLoader(loadBrief)
	a := &harness.Activities{Repo: svc.Repo, Gateway: g, SpoolRoot: t.TempDir()}
	a.Repo.LoadBrief = loadBrief
	a.Authorize = func(c context.Context, ws, actor, project string) error {
		return store.CheckProject(c, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	}
	svc.SetDramaScriptAdopter(func(r *http.Request, p harness.ProductionPlan, artifact string, in data.DramaScriptAdoptionRequest) (domain.Result, error) {
		who, _ := Principal(r)
		return store.AdoptDramaCandidate(r.Context(), who, p.Scope.ProjectID, p.ID, artifact, in)
	}, func(r *http.Request, p harness.ProductionPlan, artifact, command string) (domain.Result, error) {
		who, _ := Principal(r)
		return store.ReadDramaCandidateAdoption(r.Context(), who, p.Scope.ProjectID, p.ID, artifact, command)
	})
	api.Runtime = svc.Handler()
	api.DomainMethods = svc
	api.Gateway = g
	origin := os.Getenv("ORAFO_CREATIVE_TEAM_BROWSER_WEB_ORIGIN")
	if origin == "" {
		origin = "http://127.0.0.1:5287"
	}
	api.AllowedOrigins[origin] = true
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "创作团队隔离验收", "password": "creative-team-local-only-password"}, nil, "")
	sessionBody := asRow(t, setup, 201)
	cookies := setup.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatal("expected actual session cookie")
	}
	cookie := cookies[0]
	csrf := domain.String(sessionBody, "csrfToken")
	user := sessionBody["user"].(map[string]any)
	userID := user["id"].(string)
	api.developerUserIDs = map[string]bool{userID: true}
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
	call("GET", "/api/v1/auth/session", nil, 200, &sessionBody)
	var project domain.Project
	call("POST", "/api/v1/projects", domain.Row{"name": "创作团队两个冻结版本", "kind": "blank", "description": "只用本地确定性模型，候选不采用"}, 201, &project)
	var principal data.Principal
	var session data.Session
	if err := json.Unmarshal(mustCreativeTeamBrowserJSON(t, sessionBody), &session); err != nil {
		t.Fatal(err)
	}
	principal = data.Principal{UserID: userID, WorkspaceID: domain.String(sessionBody["workspace"].(map[string]any), "id"), Role: "owner"}
	target := domain.ID()
	command := domain.Command{CommandID: domain.ID(), Type: "entity.create", SchemaVersion: 1, WorkspaceID: principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: principal.UserID}, Scope: domain.Scope{}, ExpectedRevisions: map[string]int64{}, Payload: mustCreativeTeamBrowserJSON(t, domain.Row{"id": target, "type": "note", "title": "封口的发现", "content": "林青把封好的信放在桌上。她看见封口破损，手停了一下。"}), CorrelationID: domain.ID()}
	if _, err := store.Execute(ctx, principal, command); err != nil {
		t.Fatal(err)
	}
	persona, ok := creativeteam.PersonaByID("episode_writer")
	if !ok {
		t.Fatal("missing writer catalog")
	}
	definition := persona.Definition
	publish := func(version int, head, activation int64) creativeteam.Ref {
		t.Helper()
		d := definition
		d.ProfessionalPrompt += fmt.Sprintf("\nCREATIVE_TEAM_BROWSER_V%d", version)
		var saved creativeteam.CommandReceipt
		call("POST", "/api/v1/developer/creative-team/documents", creativeteam.SaveInput{CommandID: domain.ID(), Kind: creativeteam.DefinitionKind, Key: d.PersonaID, ExpectedRevision: head, Document: mustCreativeTeamBrowserJSON(t, d)}, 200, &saved)
		for _, action := range []string{"validate", "stage", "activate"} {
			var result creativeteam.CommandReceipt
			call("POST", "/api/v1/developer/creative-team/documents/definition/episode_writer/actions", creativeteam.ActionInput{CommandID: domain.ID(), Action: action, Revision: saved.Ref.Revision, Digest: saved.Ref.Digest, ExpectedActivationRevision: activation}, 200, &result)
			if action == "activate" && (!result.Enabled || result.Ref != saved.Ref) {
				t.Fatal("definition was not actually activated", result)
			}
		}
		return saved.Ref
	}
	prepare := func() (harness.DramaPreparedPublic, harness.DramaAdmissionReceipt) {
		t.Helper()
		limits := map[string]int{"inputTokenLimit": 200000, "outputTokenLimit": 1024, "maxModelSteps": 3, "maxToolCalls": 8, "maxContextBytes": 65536, "maxContextItems": 8, "maxObservationFrames": 0, "maxAudioSeconds": 0, "deadlineMs": 600000, "maxSchemaRepairRounds": 0, "maxSemanticReworkRounds": 1}
		var public json.RawMessage
		call("POST", "/api/v1/runtime/drama-agents/v1/plans/prepare", domain.Row{"projectId": project.ID, "branchId": project.BranchID, "commandId": domain.ID(), "targetObjectId": target, "expectedObjectRevision": 1, "taskType": "episode.draft", "goal": "用可拍的动作保留封口破损这一事实，生成待审候选", "budget": harness.Budget{MaxSteps: 3, MaxOutputTokens: 1024, MaxDurationSeconds: 600}, "limits": limits}, 200, &public)
		if strings.Contains(string(public), `"creativeTeam"`) || strings.Contains(string(public), `"professionalPrompt"`) || strings.Contains(string(public), "CREATIVE_TEAM_BROWSER_V") {
			t.Fatal("public preparation leaked private configuration")
		}
		var prepared harness.DramaPreparedPublic
		if err := json.Unmarshal(public, &prepared); err != nil {
			t.Fatal(err)
		}
		var admitted harness.DramaAdmissionReceipt
		call("POST", "/api/v1/runtime/drama-agents/v1/plans", domain.Row{"projectId": project.ID, "branchId": project.BranchID, "commandId": domain.ID(), "prepareCommandId": prepared.CommandID, "expectedInputDigest": prepared.InputDigest, "approveTextCalls": 3, "approveOutputTokensPerCall": 1024}, 202, &admitted)
		return prepared, admitted
	}
	assertFrozenPrepared := func(prepared harness.DramaPreparedPublic, ref creativeteam.Ref) {
		t.Helper()
		if prepared.PreparationPolicy == nil || prepared.PreparationPolicy.DefinitionRef == nil || *prepared.PreparationPolicy.DefinitionRef != ref || prepared.PreparationPolicy.DefinitionSource != "creative_team" {
			t.Fatal("public preparation policy did not retain the original configuration ref", prepared.PreparationPolicy)
		}
		var raw []byte
		if err := store.Pool.QueryRow(ctx, `SELECT snapshot FROM drama_agent_prepares WHERE command_id=$1 AND actor_id=$2 AND workspace_id=$3`, prepared.CommandID, principal.UserID, principal.WorkspaceID).Scan(&raw); err != nil {
			t.Fatal("missing private frozen preparation", err)
		}
		var frozen harness.DramaPrepared
		if err := json.Unmarshal(raw, &frozen); err != nil || frozen.CreativeTeam == nil || frozen.CreativeTeam.DefinitionRef == nil || *frozen.CreativeTeam.DefinitionRef != ref || frozen.CreativeTeam.Definition == nil || !strings.Contains(frozen.CreativeTeam.Definition.ProfessionalPrompt, fmt.Sprintf("CREATIVE_TEAM_BROWSER_V%d", ref.Revision)) {
			t.Fatal("private preparation did not freeze the original professional definition", err)
		}
	}
	execute := func(admitted harness.DramaAdmissionReceipt, ref creativeteam.Ref) domain.Row {
		t.Helper()
		tick, err := a.ProductionReconcile(ctx, harness.ProductionTickInput{PlanID: admitted.PlanID})
		if err != nil || len(tick.Dispatch) != 1 {
			t.Fatal("actual Production dispatch", tick, err)
		}
		dispatch := tick.Dispatch[0]
		if dispatch.RunID != admitted.RunID {
			t.Fatal("different original Run")
		}
		if _, err = a.Repo.Transition(ctx, admitted.RunID, harness.Running, ""); err != nil {
			t.Fatal(err)
		}
		complete := false
		for step := 1; step <= 3; step++ {
			result, e := a.ExecuteStep(ctx, harness.StepInput{RunID: admitted.RunID, Step: step})
			if e != nil {
				t.Fatal(e)
			}
			if result.Outcome == "completed" {
				complete = true
				break
			}
			if result.Outcome != "continue" {
				t.Fatal("unexpected Runtime outcome", result)
			}
		}
		if !complete {
			t.Fatal("original run did not complete")
		}
		if _, err = a.Repo.Transition(ctx, admitted.RunID, harness.Succeeded, ""); err != nil {
			t.Fatal(err)
		}
		if _, err = a.ProductionFinish(ctx, dispatch); err != nil {
			t.Fatal(err)
		}
		var artifact string
		if err = store.Pool.QueryRow(ctx, `SELECT id FROM production_artifacts WHERE task_id=$1 AND generation=$2 AND run_id=$3 AND contract_passed`, admitted.TaskID, admitted.Generation, admitted.RunID).Scan(&artifact); err != nil {
			t.Fatal("missing actual writer candidate", err)
		}
		var detail creativeteam.TraceDetail
		call("GET", fmt.Sprintf("/api/v1/developer/creative-team/traces/%s/generations/%d?projectId=%s&branchId=%s", admitted.TaskID, admitted.Generation, project.ID, project.BranchID), nil, 200, &detail)
		if detail.Trace.DefinitionRef == nil || detail.Trace.DefinitionRef.Revision != ref.Revision || detail.Trace.State != "succeeded" || detail.Trace.Counts.Reads < 1 || detail.Trace.Counts.Artifacts != 1 || detail.Trace.Counts.Adoptions != 0 {
			t.Fatal("actual frozen trace/candidate mismatch", detail)
		}
		return domain.Row{"ref": ref, "taskId": admitted.TaskID, "generation": admitted.Generation, "runId": admitted.RunID, "planId": admitted.PlanID, "artifactId": artifact, "sourceDigest": detail.Trace.SourceDigest, "inputDigest": detail.Trace.InputDigest, "promptMarker": fmt.Sprintf("CREATIVE_TEAM_BROWSER_V%d", ref.Revision)}
	}
	firstRef := publish(1, 0, 0)
	firstPrepared, firstAdmission := prepare()
	assertFrozenPrepared(firstPrepared, firstRef)
	secondRef := publish(2, 1, 1)
	// Activation changed before v1 executes. Its provider request must retain v1.
	first := execute(firstAdmission, firstRef)
	secondPrepared, secondAdmission := prepare()
	assertFrozenPrepared(secondPrepared, secondRef)
	second := execute(secondAdmission, secondRef)
	if first["sourceDigest"] != second["sourceDigest"] || first["inputDigest"] == second["inputDigest"] {
		t.Fatal("source and versioned total input digests were conflated")
	}
	score := 3
	evaluation := creativeteam.EvaluationRequest{CommandID: domain.ID(), ProjectID: project.ID, BranchID: project.BranchID, TaskID: firstAdmission.TaskID, Generation: firstAdmission.Generation, DefinitionRef: creativeteam.InsightRef{Kind: "definition", ID: firstRef.ID, Revision: firstRef.Revision, Digest: firstRef.Digest}, ArtifactID: first["artifactId"].(string), Score: &score, Verdict: "needs_revision", Comment: "本地确定性样本，只记录可拍动作与原读取依据；不代表真实模型质量。"}
	var evaluationReceipt creativeteam.EvaluationReceipt
	call("POST", "/api/v1/developer/creative-team/evaluations", evaluation, 200, &evaluationReceipt)
	if calls.Load() != 4 {
		t.Fatal("unexpected loopback request count", calls.Load())
	}
	listener, err := net.Listen("tcp", "127.0.0.1:8886")
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: api}
	go server.Serve(listener)
	defer server.Close()
	info := domain.Row{"api": "http://127.0.0.1:8886", "webOrigin": origin, "isolatedSchema": true, "supplier": "deterministic-loopback-only", "schema": store.Pool.Config().ConnConfig.RuntimeParams["search_path"], "session": sessionBody, "cookie": domain.Row{"name": cookie.Name, "value": cookie.Value, "domain": "127.0.0.1", "path": "/", "httpOnly": true, "sameSite": "Lax"}, "csrfToken": csrf, "projectId": project.ID, "branchId": project.BranchID, "targetObjectId": target, "personaId": "episode_writer", "versions": []domain.Row{first, second}, "evaluation": evaluation, "evaluationReceipt": evaluationReceipt, "wireCount": calls.Load()}
	for _, name := range []string{"fixture.json", "ready.json"} {
		if err = os.WriteFile(filepath.Join(dir, name), mustCreativeTeamBrowserJSON(t, info), 0600); err != nil {
			t.Fatal(err)
		}
	}
	defer os.Remove(ready)
	t.Log("creative-team browser fixture ready", ready)
	deadline := time.Now().Add(20 * time.Minute)
	for time.Now().Before(deadline) {
		if _, err = os.Stat(stop); err == nil {
			if calls.Load() != 4 {
				t.Fatal("browser browsing/evaluation unexpectedly dispatched models", calls.Load())
			}
			t.Log("browser fixture complete; four original local requests, no browser model dispatch")
			return
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatal("creative-team browser fixture timed out")
}

func mustCreativeTeamBrowserJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
