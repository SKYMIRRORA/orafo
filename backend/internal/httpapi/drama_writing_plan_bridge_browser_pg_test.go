package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"orafo/internal/assets"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/drama"
	"orafo/internal/gateway"
	"orafo/internal/harness"
)

const bridgeBrowserOriginal = "周拿起钥匙，摸过刻痕。"
const bridgeBrowserNative = "周把钥匙对准门锁，指尖停在相同的刻痕上，抬眼追问来人。"

// The ordinary app talks to the actual authenticated API and a fresh PostgreSQL
// schema. Only the external text supplier is replaced. The small dispatcher uses
// the same Runtime activities as the worker; this is not a Temporal-service test
// or an assertion about a commercial model's professional writing quality.
func TestWritingPlanBridgeBrowserFixturePG(t *testing.T) {
	dir := os.Getenv("ORAFO_WRITING_BRIDGE_BROWSER_FIXTURE_DIR")
	if dir == "" {
		t.Skip("opt-in isolated full App/API/PG writing bridge fixture")
	}
	reopenDir := os.Getenv("ORAFO_WRITING_BRIDGE_BROWSER_REOPEN_DIR")
	var previous bridgeBrowserReopen
	if reopenDir != "" {
		previous = writingBridgeBrowserReopen(t, reopenDir)
	}
	api, store := writingBridgeBrowserAPI(t, dir, previous.Schema)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if reopenDir != "" {
		var generations, attempts, finished, definitions, artifacts, adoptions, saves int
		if err := store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM production_task_runs),(SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM runtime_runs WHERE state='succeeded'),(SELECT count(*) FROM creative_team_documents),(SELECT count(*) FROM production_artifacts),(SELECT count(*) FROM drama_script_adoptions),(SELECT count(*) FROM commands WHERE type='script.save')`).Scan(&generations, &attempts, &finished, &definitions, &artifacts, &adoptions, &saves); err != nil || generations != previous.Stages || attempts != int(previous.WireCalls) || finished != previous.Stages || artifacts != previous.Stages || definitions != 2 || adoptions != 0 || saves != 0 {
			t.Fatal("retained schema no longer matches its original successful-stage checkpoint", err)
		}
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	ready, stop := filepath.Join(dir, "ready.json"), filepath.Join(dir, "stop")
	for _, path := range []string{ready, stop} {
		if _, err := os.Stat(path); err == nil {
			t.Fatal("use a new evidence directory; original fixture evidence is retained")
		}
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
		t.Fatal("professional protocol fixture payloads unavailable", err)
	}
	var wireCalls atomic.Int32
	var evidenceMu sync.Mutex
	wires := []domain.Row{}
	if reopenDir != "" {
		wires = previous.Wires
		wireCalls.Store(previous.WireCalls)
	}
	supplierHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" {
			http.Error(w, "only the isolated local text route is supported", 400)
			return
		}
		callNumber := wireCalls.Add(1)
		var input struct {
			Messages []gateway.Message `json:"messages"`
			Tools    json.RawMessage   `json:"tools"`
		}
		if json.NewDecoder(r.Body).Decode(&input) != nil {
			http.Error(w, "invalid local text request", 400)
			return
		}
		var taskType, inputDigest, system string
		reads := map[string]map[string]any{}
		var submitted json.RawMessage
		for _, message := range input.Messages {
			if message.Role == "system" {
				system += message.Content
			}
			var value map[string]any
			if json.Unmarshal([]byte(message.Content), &value) != nil {
				continue
			}
			if message.Role == "user" {
				if kind, ok := value["taskType"].(string); ok {
					taskType = kind
					inputDigest, _ = value["inputDigest"].(string)
				}
			}
			if message.Role == "tool" {
				ref, _ := value["inputRefId"].(string)
				if ref == "" {
					ref, _ = value["scriptRefId"].(string)
				}
				if ref != "" {
					reads[ref] = value
				}
				if id, ok := value["proposalRefId"].(string); ok && id != "" {
					if err := store.Pool.QueryRow(ctx, `SELECT payload FROM drama_agent_proposals WHERE id=$1 AND input_digest=$2 AND operation_id<>'drama.role.result'`, id, inputDigest).Scan(&submitted); err != nil {
						http.Error(w, "actual submitted original payload is unavailable", 400)
						return
					}
				}
			}
		}
		var bindingRaw []byte
		if !domain.ValidSHA256(inputDigest) || store.Pool.QueryRow(ctx, `SELECT binding FROM drama_agent_task_bindings WHERE input_digest=$1`, inputDigest).Scan(&bindingRaw) != nil {
			http.Error(w, "actual immutable task binding is missing", 400)
			return
		}
		var binding harness.DramaTaskBinding
		if json.Unmarshal(bindingRaw, &binding) != nil || binding.TaskType != taskType || binding.CreativeTeam == nil || binding.CreativeTeam.Definition == nil || !strings.Contains(system, binding.CreativeTeam.Definition.ProfessionalPrompt) {
			http.Error(w, "actual fixed configuration did not reach the supplier", 400)
			return
		}
		professional := strings.HasPrefix(taskType, "professional.")
		if taskType != "professional.episode_writer" && taskType != "professional.script_reviewer" && taskType != "episode.revise" && taskType != "script.recheck" {
			http.Error(w, "this isolated supplier has no other task capability", 400)
			return
		}
		wanted := []string{}
		readableRefs := []string{"script-source", "writing-plan", "writing-plan-review", "candidate-script"}
		if professional {
			readableRefs = []string{"professional-source", "professional-previous", "candidate-source"}
		}
		for _, ref := range readableRefs {
			for _, resource := range binding.Resources {
				if resource.InputRefID == ref {
					wanted = append(wanted, ref)
				}
			}
		}
		reply := domain.Row{"role": "assistant", "content": ""}
		toolCalls := []any{}
		var supplierContractError error
		operations, _ := drama.Task(binding.TaskType)
		operationIDs := append(append([]string{}, operations.OperationIDs...), drama.WritingPlanReadOperation)
		tool := func(name string, args any) {
			encoded, _ := json.Marshal(args)
			operationID := ""
			for _, candidate := range operationIDs {
				if strings.ReplaceAll(candidate, ".", "_") == name {
					operationID = candidate
					break
				}
			}
			if operationID == "" {
				supplierContractError = fmt.Errorf("isolated supplier emitted an unmapped operation %s", name)
			} else if err := drama.ValidateArguments(operationID, encoded); err != nil {
				supplierContractError = fmt.Errorf("isolated supplier %s argument contract: %w", operationID, err)
				_ = write("supplier-contract-error.json", domain.Row{"operationId": operationID, "arguments": args, "error": err.Error()})
			}
			id := fmt.Sprintf("writing-bridge-%d-%d", callNumber, len(toolCalls))
			toolCalls = append(toolCalls, domain.Row{"id": id, "type": "function", "function": domain.Row{"name": name, "arguments": string(encoded)}})
		}
		phase := "read"
		for _, ref := range wanted {
			if reads[ref] != nil {
				continue
			}
			operation := "drama_professional_input_read"
			if !professional {
				operation = "drama_script_revision_read"
				if strings.HasPrefix(ref, "writing-plan") {
					operation = "drama_writing_plan_read"
				}
			}
			tool(operation, domain.Row{"inputRefId": ref})
		}
		if len(toolCalls) == 0 && len(submitted) == 0 {
			phase = "submit"
			for _, ref := range wanted {
				coverage, ok := reads[ref]["coverage"].(map[string]any)
				if !ok || coverage["complete"] != true || coverage["readReceiptId"] == "" {
					http.Error(w, "all original source reads must actually be complete", 400)
					return
				}
			}
			var payload domain.Row
			operation := ""
			if professional {
				if json.Unmarshal(payloads[binding.RoleID], &payload) != nil {
					http.Error(w, "typed professional fixture missing", 400)
					return
				}
				payload["limitations"] = []any{} // No unresolved text issue; the profile grants no media rights.
				refs, receipts := []string{}, []string{}
				for _, ref := range wanted {
					refs = append(refs, ref)
					receipts = append(receipts, reads[ref]["coverage"].(map[string]any)["readReceiptId"].(string))
				}
				payload["evidence"] = domain.Row{"sourceRefIds": refs, "readReceiptIds": receipts}
				if taskType == "professional.episode_writer" && binding.Generation > 1 {
					previous, _ := json.Marshal(reads["professional-previous"]["data"])
					if !strings.Contains(string(previous), "周询问钥匙来历") {
						http.Error(w, "the original previous candidate was not actually read", 400)
						return
					}
					payload["sceneBeats"].([]any)[0].(map[string]any)["turn"] = "周看到钥匙上与门锁相同的刻痕，停手追问来源"
					payload["dialogueNotes"].([]any)[0].(map[string]any)["suggestedLine"] = "这道刻痕和门锁一样，告诉我是谁交给你的。"
				}
				if taskType == "professional.script_reviewer" {
					findings, resolutions := []any{}, []any{}
					for _, resource := range binding.Resources {
						if resource.Kind != "drama_finding" {
							continue
						}
						var finding struct {
							AnchorIDs []string `json:"anchorIds"`
						}
						if json.Unmarshal(resource.Data, &finding) != nil || len(finding.AnchorIDs) != 1 {
							http.Error(w, "original professional finding locator is missing", 400)
							return
						}
						resolutions = append(resolutions, domain.Row{"findingId": resource.ID, "path": finding.AnchorIDs[0], "outcome": "supported", "evidence": "实际读取当前候选，定位字段已补清可见线索与对白。"})
					}
					if len(resolutions) == 0 {
						for i, path := range []string{"/sceneBeats/0/turn", "/dialogueNotes/0/suggestedLine"} {
							findings = append(findings, domain.Row{"findingId": []string{"turn-issue", "dialogue-issue"}[i], "code": "PROFESSIONAL_EPISODE_REVISION", "path": path, "sourceRefId": "candidate-source", "location": path, "severity": "warning", "issue": "交接动机需要更明确的可见线索", "suggestedRevision": "只调整定位字段，保留其他创作方案", "recheckRule": "实际读取返工后同一字段，核对原来源中的可见动机。"})
						}
					}
					payload["findings"] = findings
					payload["candidateReview"] = domain.Row{"schemaVersion": 1, "reviewerTaskType": taskType, "subjectTaskType": "professional.episode_writer", "reviewedRefId": "candidate-source", "resolutions": resolutions}
				}
				operation = strings.ReplaceAll("drama.professional."+binding.RoleID+".submit", ".", "_")
			} else {
				var original, candidate bridgeBrowserBlockRead
				readRaw, _ := json.Marshal(reads["script-source"])
				if json.Unmarshal(readRaw, &original) != nil {
					http.Error(w, "original manuscript read is invalid", 400)
					return
				}
				if taskType == "episode.revise" {
					if binding.WritingPlan == nil || reads["writing-plan"] == nil || reads["writing-plan-review"] == nil {
						http.Error(w, "native implementation must actually read both fixed advisories", 400)
						return
					}
					var action bridgeBrowserBlock
					for _, block := range original.Blocks {
						if block.Kind == "action" && block.Text == bridgeBrowserOriginal {
							action = block
						}
					}
					if action.BlockID == "" {
						http.Error(w, "synthetic action was not present in the actual frozen manuscript", 400)
						return
					}
					action.Text = bridgeBrowserNative
					payload = domain.Row{"episodeId": "ep-1", "baseRefId": "script-source", "mode": "patch", "blocks": []any{}, "patches": []any{domain.Row{"op": "replace_block", "blockId": action.BlockID, "expectedContentRevision": int64(1), "newBlocks": []any{action}}}, "sceneIntents": []any{domain.Row{"sceneId": action.SceneID, "objective": "用可拍动作落实已审方案", "turningBeatId": "key-trace", "visibleEvidence": []string{"钥匙与门锁上的相同刻痕"}}}, "stateChanges": []any{}, "adaptationAdditions": []any{}, "impactTargets": []string{action.BlockID}, "unresolved": []string{}}
					operation = "drama_script_patch_propose"
				} else {
					readRaw, _ = json.Marshal(reads["candidate-script"])
					if json.Unmarshal(readRaw, &candidate) != nil {
						http.Error(w, "actual candidate read is invalid", 400)
						return
					}
					ids := []string{}
					anchor := ""
					for _, block := range candidate.Blocks {
						ids = append(ids, block.BlockID)
						if block.Text == bridgeBrowserNative {
							anchor = block.BlockID
						}
					}
					if anchor == "" {
						http.Error(w, "independent native review did not read the actual new text", 400)
						return
					}
					payload = domain.Row{"reviewedRefId": "candidate-script", "reviewScope": domain.Row{"episodeIds": []string{"ep-1"}, "sceneIds": candidate.SceneIDs, "blockIds": ids}, "coverage": domain.Row{"readReceiptIds": []string{original.Coverage.ReadReceiptID, candidate.Coverage.ReadReceiptID}, "omittedTargets": []string{}}, "criteria": []any{domain.Row{"criterion": "filmability", "outcome": "supported", "anchorIds": []string{anchor}, "explanation": "已实际读取完整原文与候选；保留钥匙线索，以可拍动作落实方案。"}}, "findings": []any{}, "resolvedFindingIds": []string{}, "unresolved": []string{}}
					operation = "drama_review_findings_submit"
				}
			}
			arguments := domain.Row{"expectedInputDigest": inputDigest, "payload": payload}
			if professional {
				arguments["replacesProposalId"] = nil
			}
			tool(operation, arguments)
		} else if len(toolCalls) == 0 {
			phase = "final"
			result, _ := json.Marshal(drama.RoleResult{SchemaVersion: 1, TaskType: taskType, InputDigest: inputDigest, Payload: submitted, Unresolved: []string{}})
			reply["content"] = string(result)
		}
		if supplierContractError != nil {
			http.Error(w, supplierContractError.Error(), http.StatusBadRequest)
			return
		}
		if len(toolCalls) > 0 {
			reply["tool_calls"] = toolCalls
		}
		n := callNumber
		evidenceMu.Lock()
		messageJSON, _ := json.Marshal(input.Messages)
		var toolsJSON any
		_ = json.Unmarshal(input.Tools, &toolsJSON)
		toolJSON, _ := json.Marshal(toolsJSON)
		wires = append(wires, domain.Row{"call": n, "phase": phase, "taskType": taskType, "taskId": binding.TaskID, "generation": binding.Generation, "inputDigest": inputDigest, "sourceRefs": wanted, "definitionRef": binding.CreativeTeam.DefinitionRef, "ordinaryWritingWorkflow": binding.OrdinaryWritingWorkflow, "writingPlan": binding.WritingPlan, "wireContextUTF8Bytes": len(messageJSON) + len(toolJSON)})
		err := write("wire-events.json", wires)
		evidenceMu.Unlock()
		if err != nil {
			http.Error(w, "isolated evidence write failed", 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(domain.Row{"id": fmt.Sprintf("writing-bridge-local-%d", n), "choices": []any{domain.Row{"index": 0, "message": reply, "finish_reason": "stop"}}, "usage": domain.Row{"prompt_tokens": 20, "completion_tokens": 10}})
	})
	supplier := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured := httptest.NewRecorder()
		supplierHandler.ServeHTTP(captured, r)
		if captured.Code >= 400 {
			_ = write("supplier-error.json", domain.Row{"status": captured.Code, "reason": strings.TrimSpace(captured.Body.String()), "path": r.URL.Path})
		}
		for key, values := range captured.Header() {
			w.Header()[key] = values
		}
		w.WriteHeader(captured.Code)
		_, _ = w.Write(captured.Body.Bytes())
	}))
	if reopenDir != "" {
		endpoint, _ := url.Parse(previous.SupplierEndpoint)
		_ = supplier.Listener.Close()
		supplier.Listener, err = net.Listen("tcp", endpoint.Host)
		if err != nil {
			t.Fatal("original isolated supplier endpoint could not be rebound", err)
		}
	}
	supplier.Start()
	defer supplier.Close()
	g := &gateway.Gateway{Text: gateway.Channel{Endpoint: supplier.URL + "/v1/chat/completions", Model: "writing-bridge-browser-loopback", APIKey: "isolated-loopback-only", AllowHTTP: true}, Client: supplier.Client()}
	svc := harness.NewService(store.Pool, nil, g)
	svc.SetAuthorize(func(r *http.Request) (string, string, error) {
		principal, ok := Principal(r)
		if !ok {
			return "", "", domain.E("forbidden", "login required")
		}
		return principal.WorkspaceID, principal.UserID, nil
	})
	svc.SetProjectAccess(func(c context.Context, ws, actor, project string) error {
		return store.CheckProject(c, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	})
	svc.SetDramaDeveloperAuthorize(func(*http.Request) error { return domain.E("forbidden", "fixture execution identity is ordinary") })
	svc.SetDramaScriptAdopter(func(r *http.Request, plan harness.ProductionPlan, artifact string, in data.DramaScriptAdoptionRequest) (domain.Result, error) {
		principal, _ := Principal(r)
		return store.AdoptDramaCandidate(r.Context(), principal, plan.Scope.ProjectID, plan.ID, artifact, in)
	}, func(r *http.Request, plan harness.ProductionPlan, artifact, command string) (domain.Result, error) {
		principal, _ := Principal(r)
		return store.ReadDramaCandidateAdoption(r.Context(), principal, plan.Scope.ProjectID, plan.ID, artifact, command)
	})
	loadBrief := func(context.Context, harness.Scope) (domain.BriefInputSnapshot, error) {
		return domain.BriefInputSnapshot{BriefID: "writing-bridge-isolated", Revision: 1, Ready: true, Text: "独立合成资料的完整流程验证", Revisions: map[string]int64{"brief": 1}}, nil
	}
	svc.SetBriefLoader(loadBrief)
	activities := &harness.Activities{Repo: svc.Repo, Gateway: g, SpoolRoot: t.TempDir()}
	activities.Repo.LoadBrief = loadBrief
	activities.Authorize = func(c context.Context, ws, actor, project string) error {
		return store.CheckProject(c, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	}
	api.Runtime, api.DomainMethods, api.Gateway = svc.Handler(), svc, g
	const origin = "http://127.0.0.1:5348"
	api.AllowedOrigins[origin] = true
	loginName, password := previous.LoginName, previous.Password
	definitionRefs := previous.DefinitionRefs
	var session domain.Row
	var cookie *http.Cookie
	if reopenDir == "" {
		loginName = "writing-bridge-" + domain.ID()[:8]
		password = domain.ID() + "-" + domain.ID()[:24]
		setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": loginName, "password": password}, nil, "")
		session = asRow(t, setup, http.StatusCreated)
		cookies := setup.Result().Cookies()
		if len(cookies) != 1 {
			t.Fatal("actual authentication cookie missing")
		}
		cookie = cookies[0]
		userID := domain.String(session["user"].(map[string]any), "id")
		api.developerUserIDs = map[string]bool{userID: true} // Configuration setup only.
		session = asRow(t, request(api, "GET", "/api/v1/auth/session", nil, cookie, ""), 200)
		csrf := domain.String(session, "csrfToken")
		definitionRefs = map[string]creativeteam.Ref{}
		for _, role := range []string{"episode_writer", "script_reviewer"} {
			persona, ok := creativeteam.PersonaByID(role)
			if !ok {
				t.Fatal("fixed writing persona missing")
			}
			definition := persona.Definition
			definition.Limits = creativeteam.HardLimits()
			definition.Limits["maxContextBytes"] = 65536
			definition.Limits["inputTokenLimit"] = 69632
			definition.Limits["outputTokenLimit"] = 4096
			definition.Limits["maxModelSteps"] = 6
			definition.ProfessionalPrompt += "\nWRITING_BRIDGE_BROWSER_FIXED_" + role
			task, err := drama.Task("professional." + role)
			if err != nil {
				t.Fatal(err)
			}
			known := map[string]bool{}
			for _, operation := range definition.OperationIDs {
				known[operation] = true
			}
			for _, operation := range task.OperationIDs {
				if !known[operation] {
					definition.OperationIDs = append(definition.OperationIDs, operation)
					known[operation] = true
				}
			}
			if role == "episode_writer" && !known[drama.WritingPlanReadOperation] {
				definition.OperationIDs = append(definition.OperationIDs, drama.WritingPlanReadOperation)
			}
			body, _ := json.Marshal(definition)
			savedResponse := request(api, "POST", "/api/v1/developer/creative-team/documents", creativeteam.SaveInput{CommandID: domain.ID(), Kind: creativeteam.DefinitionKind, Key: role, Document: body}, cookie, csrf)
			if savedResponse.Code != http.StatusOK {
				t.Fatal("real configuration save failed", savedResponse.Code, savedResponse.Body.String())
			}
			var saved creativeteam.CommandReceipt
			if err = json.Unmarshal(savedResponse.Body.Bytes(), &saved); err != nil {
				t.Fatal(err)
			}
			definitionRefs[role] = saved.Ref
			for _, action := range []string{"validate", "stage", "activate"} {
				response := request(api, "POST", "/api/v1/developer/creative-team/documents/definition/"+role+"/actions", creativeteam.ActionInput{CommandID: domain.ID(), Action: action, Revision: saved.Ref.Revision, Digest: saved.Ref.Digest}, cookie, csrf)
				if response.Code != http.StatusOK {
					t.Fatal("real configuration action failed", action, response.Code, response.Body.String())
				}
			}
		}
	} else {
		login := request(api, "POST", "/api/v1/auth/login", domain.Row{"name": loginName, "password": password}, nil, "")
		session = asRow(t, login, http.StatusOK)
		cookies := login.Result().Cookies()
		if len(cookies) != 1 || domain.String(session["user"].(map[string]any), "id") != domain.String(previous.Session["user"].(map[string]any), "id") {
			t.Fatal("explicit reopen did not preserve the original isolated actor")
		}
		cookie = cookies[0]
	}
	api.developerUserIDs = map[string]bool{}
	session = asRow(t, request(api, "GET", "/api/v1/auth/session", nil, cookie, ""), 200)
	if session["developer"] != false {
		t.Fatal("execution account must be ordinary")
	}
	controlToken := previous.ControlToken
	if controlToken == "" {
		controlToken = domain.ID()
	}
	counts := func() (domain.Row, error) {
		var plans, tasks, generations, runs, attempts, artifacts, findings, closures, adoptions, scriptSaves, allScriptSaves int64
		err := store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM production_plans),(SELECT count(*) FROM production_tasks),(SELECT count(*) FROM production_task_runs),(SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM production_artifacts),(SELECT count(*) FROM drama_agent_findings),(SELECT count(*) FROM drama_agent_finding_reviews),(SELECT count(*) FROM drama_script_adoptions WHERE result IS NOT NULL),(SELECT count(*) FROM commands WHERE type='script.save' AND correlation_id IN(SELECT id FROM production_plans)),(SELECT count(*) FROM commands WHERE type='script.save')`).Scan(&plans, &tasks, &generations, &runs, &attempts, &artifacts, &findings, &closures, &adoptions, &scriptSaves, &allScriptSaves)
		if err != nil {
			return nil, err
		}
		rows, err := store.Pool.Query(ctx, `SELECT t.id,t.generation,g.generation,t.state,g.run_id,b.task_type,b.input_digest,(SELECT count(*) FROM drama_agent_tool_calls c WHERE c.task_id=t.id AND c.generation=g.generation AND c.status='succeeded'),(SELECT count(*) FROM drama_agent_proposals p WHERE p.task_id=t.id AND p.generation=g.generation AND p.operation_id='drama.role.result'),COALESCE((b.binding#>>'{limits,maxModelSteps}')::bigint,0),COALESCE((b.binding#>>'{limits,outputTokenLimit}')::bigint,0),COALESCE((b.binding#>>'{limits,maxContextBytes}')::bigint,0),COALESCE((SELECT max((a.render->>'estimatedTokens')::bigint) FROM runtime_attempts a WHERE a.run_id=g.run_id),0) FROM production_tasks t JOIN production_task_runs g ON g.task_id=t.id JOIN drama_agent_task_bindings b ON b.task_id=t.id AND b.generation=g.generation ORDER BY t.created_at,t.id,g.generation`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		receipts := []domain.Row{}
		for rows.Next() {
			var task, state, run, taskType, digest string
			var currentGeneration, generation, tools, finals, maxSteps, outputTokens, contextCap, maxContext int64
			if err = rows.Scan(&task, &currentGeneration, &generation, &state, &run, &taskType, &digest, &tools, &finals, &maxSteps, &outputTokens, &contextCap, &maxContext); err != nil {
				return nil, err
			}
			maxWireBytes := 0
			evidenceMu.Lock()
			for _, event := range wires {
				if event["taskId"] == task && fmt.Sprint(event["generation"]) == strconv.FormatInt(generation, 10) {
					measured, _ := strconv.Atoi(fmt.Sprint(event["wireContextUTF8Bytes"]))
					if measured > maxWireBytes {
						maxWireBytes = measured
					}
				}
			}
			evidenceMu.Unlock()
			receipts = append(receipts, domain.Row{"taskId": task, "currentGeneration": currentGeneration, "generation": generation, "state": state, "runId": run, "taskType": taskType, "inputDigest": digest, "succeededToolCalls": tools, "finals": finals, "budgetMaxSteps": maxSteps, "budgetOutputTokensPerCall": outputTokens, "contextBytesCap": contextCap, "dramaContextBytes": maxContext, "maxWireContextUTF8Bytes": maxWireBytes})
		}
		return domain.Row{"plans": plans, "tasks": tasks, "generations": generations, "runs": runs, "attempts": attempts, "artifacts": artifacts, "findings": findings, "closures": closures, "adoptions": adoptions, "scriptSaves": scriptSaves, "allScriptSaves": allScriptSaves, "wireCalls": wireCalls.Load(), "developer": false, "runReceipts": receipts}, rows.Err()
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/__writing-bridge-fixture/") {
			if r.Method != "GET" || r.URL.Path != "/__writing-bridge-fixture/state" || r.Header.Get("X-Fixture-Control") != controlToken {
				http.Error(w, "read-only fixture control denied", 403)
				return
			}
			value, err := counts()
			if err != nil {
				http.Error(w, "isolated state unavailable", 500)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(value)
			return
		}
		api.ServeHTTP(w, r)
	})
	listener, err := net.Listen("tcp", "127.0.0.1:8908")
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
			plans := []string{}
			for rows.Next() {
				var id string
				if err = rows.Scan(&id); err != nil {
					break
				}
				plans = append(plans, id)
			}
			rows.Close()
			if err != nil {
				workerErrors <- err
				return
			}
			for _, id := range plans {
				tick, err := activities.ProductionReconcile(ctx, harness.ProductionTickInput{PlanID: id})
				if err != nil {
					workerErrors <- err
					return
				}
				for _, dispatch := range tick.Dispatch {
					if seen[dispatch.RunID] {
						continue
					}
					seen[dispatch.RunID] = true
					if _, err = activities.Repo.Transition(ctx, dispatch.RunID, harness.Running, "isolated actual browser flow"); err != nil {
						workerErrors <- err
						return
					}
					completed := false
					for step := 1; step <= 8; step++ {
						out, err := activities.ExecuteStep(ctx, harness.StepInput{RunID: dispatch.RunID, Step: step})
						if err != nil {
							workerErrors <- err
							return
						}
						if out.Outcome == "completed" {
							completed = true
							break
						}
						if out.Outcome != "continue" {
							workerErrors <- fmt.Errorf("original Runtime outcome %s: %s", out.Outcome, out.Reason)
							return
						}
					}
					if !completed {
						workerErrors <- fmt.Errorf("bounded original task did not complete")
						return
					}
					if _, err = activities.Repo.Transition(ctx, dispatch.RunID, harness.Succeeded, "original supplier final completed"); err == nil {
						_, err = activities.ProductionFinish(ctx, dispatch)
					}
					if err != nil {
						workerErrors <- err
						return
					}
				}
			}
		}
	}()
	info := domain.Row{"api": "http://127.0.0.1:8908", "webOrigin": origin, "mode": "writing_plan_bridge", "isolatedSchema": true, "schema": store.Pool.Config().ConnConfig.RuntimeParams["search_path"], "supplier": "deterministic-loopback-only", "supplierEndpoint": g.Text.Endpoint, "reopenedFrom": reopenDir, "loginName": loginName, "password": password, "session": session, "controlToken": controlToken, "definitionRefs": definitionRefs, "originalText": bridgeBrowserOriginal, "nativeText": bridgeBrowserNative}
	if err = write("fixture.json", info); err != nil {
		t.Fatal(err)
	}
	if err = write("ready.json", domain.Row{"api": info["api"], "isolatedSchema": true, "developer": false}); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(ready)
	t.Log("isolated ordinary writing bridge API fixture ready; no commercial provider", ready)
	deadline := time.NewTimer(25 * time.Minute)
	defer deadline.Stop()
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case err := <-workerErrors:
			_ = write("worker-error.json", domain.Row{"error": err.Error()})
			var originalRows json.RawMessage
			if store.Pool.QueryRow(ctx, `SELECT jsonb_build_object('plans',(SELECT COALESCE(jsonb_agg(to_jsonb(p)),'[]') FROM production_plans p),'tasks',(SELECT COALESCE(jsonb_agg(to_jsonb(t)),'[]') FROM production_tasks t),'runs',(SELECT COALESCE(jsonb_agg(to_jsonb(r)),'[]') FROM runtime_runs r),'attempts',(SELECT COALESCE(jsonb_agg(to_jsonb(a)),'[]') FROM runtime_attempts a),'toolCalls',(SELECT COALESCE(jsonb_agg(to_jsonb(c)),'[]') FROM drama_agent_tool_calls c),'artifacts',(SELECT COALESCE(jsonb_agg(to_jsonb(a)),'[]') FROM production_artifacts a))`).Scan(&originalRows) == nil {
				_ = write("failed-original-runtime-rows.json", originalRows)
			}
			t.Fatal(err)
		case <-deadline.C:
			t.Fatal("isolated browser workflow fixture timed out")
		case <-ticker.C:
			if _, err := os.Stat(stop); err == nil {
				value, err := counts()
				if err != nil {
					t.Fatal(err)
				}
				if err = write("final-counts.json", value); err != nil {
					t.Fatal(err)
				}
				taskTypes := []string{}
				for _, event := range wires {
					if event["phase"] == "final" {
						taskTypes = append(taskTypes, event["taskType"].(string))
					}
				}
				sort.Strings(taskTypes)
				expected := []string{"episode.revise", "professional.episode_writer", "professional.episode_writer", "professional.script_reviewer", "professional.script_reviewer", "script.recheck"}
				sort.Strings(expected)
				if strings.Join(taskTypes, ",") != strings.Join(expected, ",") {
					t.Fatal("browser did not finish exactly the six explicitly requested stages", taskTypes)
				}
				for key, wanted := range map[string]int64{"plans": 1, "tasks": 5, "generations": 6, "runs": 7, "attempts": 18, "artifacts": 6, "findings": 2, "closures": 2, "adoptions": 1, "scriptSaves": 1} {
					if value[key] != wanted {
						t.Fatalf("actual persisted %s must be %d, got %v", key, wanted, value[key])
					}
				}
				if wireCalls.Load() != 18 {
					t.Fatal("the six original child Runs must use exactly eighteen actual loopback requests")
				}
				cancel()
				t.Log("actual App/API/PG workflow fixture completed; only supplier and in-process dispatch are isolated", "wireCalls", wireCalls.Load())
				return
			}
		}
	}
}

// This fixture retains its own complete schema after a failed browser run.
// The original command/Run/attempt identities remain available for diagnosis;
// it never connects to a shared database, and never starts an old data directory.
func writingBridgeBrowserAPI(t *testing.T, evidenceDir, reopenSchema string) (*Server, *data.Store) {
	t.Helper()
	rawURL := os.Getenv("ORAFO_TEST_DATABASE_URL")
	configuration, err := pgxpool.ParseConfig(rawURL)
	if err != nil || configuration.ConnConfig.Host != "127.0.0.1" || configuration.ConnConfig.Port != 15592 || configuration.ConnConfig.Database != "orafo_bridge_browser" {
		t.Fatal("writing bridge browser fixture requires its explicitly owned new loopback database")
	}
	ctx := context.Background()
	admin, err := pgxpool.NewWithConfig(ctx, configuration)
	if err != nil {
		t.Fatal(err)
	}
	schema := "writing_bridge_" + domain.ID()[:8]
	if reopenSchema != "" {
		schema = reopenSchema
	}
	if reopenSchema == "" {
		if _, err = admin.Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize()); err != nil {
			admin.Close()
			t.Fatal(err)
		}
	}
	owned := configuration.Copy()
	owned.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, owned)
	if err != nil {
		admin.Close()
		t.Fatal(err)
	}
	store := &data.Store{Pool: pool}
	t.Cleanup(func() { pool.Close(); admin.Close() })
	if err = store.Migrate(ctx, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(evidenceDir, 0700); err != nil {
		t.Fatal(err)
	}
	retained, _ := json.MarshalIndent(domain.Row{"schema": schema, "port": 15592, "database": "orafo_bridge_browser", "isolatedSchema": true, "retainedAfterExit": true}, "", "  ")
	if err = os.WriteFile(filepath.Join(evidenceDir, "retained-schema.json"), retained, 0600); err != nil {
		t.Fatal(err)
	}
	return New(store, &assets.Service{Store: store, Root: t.TempDir()}), store
}

type bridgeBrowserReopen struct {
	Schema           string                      `json:"schema"`
	SupplierEndpoint string                      `json:"supplierEndpoint"`
	LoginName        string                      `json:"loginName"`
	Password         string                      `json:"password"`
	ControlToken     string                      `json:"controlToken"`
	Session          domain.Row                  `json:"session"`
	DefinitionRefs   map[string]creativeteam.Ref `json:"definitionRefs"`
	WireCalls        int32                       `json:"wireCalls"`
	Wires            []domain.Row                `json:"-"`
	Stages           int                         `json:"-"`
}

// Explicit recovery accepts only evidence from this test's retained private
// database. It preserves provider configuration, original IDs and old replies;
// it never rewrites business rows or upgrades an old prepare's approvals.
func writingBridgeBrowserReopen(t *testing.T, dir string) bridgeBrowserReopen {
	t.Helper()
	var saved bridgeBrowserReopen
	read := func(name string, into any) {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		raw = []byte(strings.TrimPrefix(string(raw), "\ufeff"))
		if err != nil || json.Unmarshal(raw, into) != nil {
			t.Fatal("explicit isolated reopen evidence unavailable", name)
		}
	}
	read("fixture.json", &saved)
	var retained struct {
		Schema                            string
		Port                              int
		Database                          string
		IsolatedSchema, RetainedAfterExit bool
	}
	read("retained-schema.json", &retained)
	var checkpoint struct {
		Schema, SupplierEndpoint string
		WireCalls                int32
		State                    struct{ Generations, Artifacts, Adoptions, ScriptSaves int }
	}
	read("reopen-checkpoint.json", &checkpoint)
	if saved.Schema != retained.Schema || saved.Schema != checkpoint.Schema || retained.Port != 15592 || retained.Database != "orafo_bridge_browser" || !retained.IsolatedSchema || !retained.RetainedAfterExit || len(saved.Schema) != len("writing_bridge_")+8 || !strings.HasPrefix(saved.Schema, "writing_bridge_") {
		t.Fatal("explicit reopen did not match this fixture's owned schema marker")
	}
	for _, c := range strings.TrimPrefix(saved.Schema, "writing_bridge_") {
		if !strings.ContainsRune("0123456789abcdef", c) {
			t.Fatal("invalid private schema identifier")
		}
	}
	if saved.SupplierEndpoint == "" {
		saved.SupplierEndpoint = checkpoint.SupplierEndpoint
	}
	endpoint, err := url.Parse(saved.SupplierEndpoint)
	if err != nil || endpoint == nil {
		t.Fatal("invalid original isolated provider URL")
	}
	port, portErr := strconv.Atoi(endpoint.Port())
	if err != nil || portErr != nil || endpoint.Scheme != "http" || endpoint.Hostname() != "127.0.0.1" || port < 1024 || port > 65535 || endpoint.Path != "/v1/chat/completions" || saved.SupplierEndpoint != checkpoint.SupplierEndpoint || saved.LoginName == "" || saved.Password == "" || saved.ControlToken == "" || len(saved.DefinitionRefs) != 2 {
		t.Fatal("explicit reopen provider or original identity proof invalid")
	}
	read("wire-events.json", &saved.Wires)
	saved.WireCalls = checkpoint.WireCalls
	saved.Stages = checkpoint.State.Generations
	if len(saved.Wires) != int(saved.WireCalls) || (saved.Stages != 4 || saved.WireCalls != 12) && (saved.Stages != 6 || saved.WireCalls != 18) || checkpoint.State.Artifacts != saved.Stages || checkpoint.State.Adoptions != 0 || checkpoint.State.ScriptSaves != 0 {
		t.Fatal("explicit reopen requires a complete original four-stage or six-stage pre-adoption checkpoint")
	}
	finals := map[string]int{}
	for _, event := range saved.Wires {
		if event["phase"] == "final" {
			finals[fmt.Sprint(event["taskType"])]++
		}
	}
	if finals["professional.episode_writer"] != 2 || finals["professional.script_reviewer"] != 2 || saved.Stages == 6 && (finals["episode.revise"] != 1 || finals["script.recheck"] != 1) {
		t.Fatal("reopen checkpoint does not contain the original successful writing stages")
	}
	return saved
}

type bridgeBrowserBlock struct {
	BlockID   string  `json:"blockId"`
	Kind      string  `json:"kind"`
	SceneID   string  `json:"sceneId"`
	SpeakerID *string `json:"speakerId"`
	Text      string  `json:"text"`
}

type bridgeBrowserBlockRead struct {
	Blocks   []bridgeBrowserBlock `json:"blocks"`
	SceneIDs []string             `json:"sceneIds"`
	Coverage struct {
		ReadReceiptID string `json:"readReceiptId"`
	} `json:"coverage"`
}
