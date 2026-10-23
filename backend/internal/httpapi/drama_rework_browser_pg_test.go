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
	"sync/atomic"
	"testing"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
)

// Opt-in real browser fixture. Uses a fresh PostgreSQL schema, the actual app
// HTTP router and Runtime activities, with only the external supplier replaced
// by a local deterministic HTTP peer. No production testing endpoint is added.
func TestDramaReworkBrowserFixturePG(t *testing.T) {
	dir := os.Getenv("ORAFO_DRAMA_BROWSER_FIXTURE_DIR")
	if dir == "" {
		t.Skip("opt-in isolated browser fixture")
	}
	api, store := testAPI(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var calls atomic.Int32
	supplier := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []gateway.Message `json:"messages"`
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			http.Error(w, "invalid", 400)
			return
		}
		kind, digest := "", ""
		for _, m := range req.Messages {
			var c map[string]any
			if m.Role == "user" && json.Unmarshal([]byte(m.Content), &c) == nil {
				if k, ok := c["taskType"].(string); ok {
					kind = k
					digest, _ = c["inputDigest"].(string)
					break
				}
			}
		}
		var raw []byte
		if err := store.Pool.QueryRow(ctx, `SELECT binding FROM drama_agent_task_bindings WHERE input_digest=$1`, digest).Scan(&raw); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		var b harness.DramaTaskBinding
		_ = json.Unmarshal(raw, &b)
		reads := map[string]map[string]any{}
		for _, m := range req.Messages {
			if m.Role == "tool" {
				var read map[string]any
				if json.Unmarshal([]byte(m.Content), &read) == nil {
					if id, ok := read["scriptRefId"].(string); ok {
						reads[id] = read
					}
				}
			}
		}
		n := calls.Add(1)
		reply := map[string]any{"role": "assistant"}
		if len(reads) == 0 {
			tools := []any{}
			for _, res := range b.Resources {
				if res.Kind == "script" || res.Kind == "entity" || res.Kind == "candidate_script" {
					args, _ := json.Marshal(map[string]any{"inputRefId": res.InputRefID})
					tools = append(tools, map[string]any{"id": "read-" + res.InputRefID, "type": "function", "function": map[string]any{"name": "drama_script_revision_read", "arguments": string(args)}})
				}
			}
			reply["tool_calls"] = tools
			reply["content"] = ""
		} else {
			var payload map[string]any
			base := reads["script-source"]
			if kind == "episode.draft" || kind == "episode.revise" {
				blocks := base["blocks"].([]any)
				original := blocks[0].(map[string]any)
				next := map[string]any{}
				for k, v := range original {
					next[k] = v
				}
				next["text"] = "她心里忽然明白了所有真相。"
				mode := "create"
				patches := []any{}
				outBlocks := []any{next}
				if kind == "episode.revise" {
					mode = "patch"
					next["text"] = "她掀起信封，盯住破损的封口，伸出的手停在桌边。"
					patches = []any{map[string]any{"op": "replace_block", "blockId": original["blockId"], "expectedContentRevision": base["scriptRevision"], "newBlocks": []any{next}}}
					outBlocks = []any{}
				}
				payload = map[string]any{"episodeId": "ep-1", "baseRefId": "script-source", "mode": mode, "blocks": outBlocks, "patches": patches, "sceneIntents": []any{map[string]any{"sceneId": next["sceneId"], "objective": "保留封口破损的事实", "turningBeatId": "visible-discovery", "visibleEvidence": []string{"封口与停手"}}}, "stateChanges": []any{}, "adaptationAdditions": []any{}, "impactTargets": []string{}, "unresolved": []string{}}
			} else {
				subject := reads["candidate-script"]
				blocks := subject["blocks"].([]any)
				ids := []string{}
				for _, v := range blocks {
					ids = append(ids, v.(map[string]any)["blockId"].(string))
				}
				receiptIDs := []string{}
				for _, v := range reads {
					receiptIDs = append(receiptIDs, v["coverage"].(map[string]any)["readReceiptId"].(string))
				}
				findings := []any{}
				resolved := []string{}
				outcome := "supported"
				if kind == "script.audit" {
					outcome = "missing"
					findings = []any{map[string]any{"findingId": "unfilmable-action", "code": "EPISODE_UNFILMABLE_ACTION", "severity": "required", "classification": "semantic", "anchorIds": []string{ids[0]}, "evidenceIds": []string{subject["coverage"].(map[string]any)["readReceiptId"].(string)}, "expectedChange": "用查看封口和停手表达发现", "ownerTaskType": "episode.revise", "recheckRule": "新稿必须有可拍动作，保留封口破损"}}
				} else {
					for _, v := range b.Resources {
						if v.Kind == "drama_finding" {
							resolved = append(resolved, v.ID)
						}
					}
				}
				payload = map[string]any{"reviewedRefId": "candidate-script", "reviewScope": map[string]any{"episodeIds": []string{"ep-1"}, "sceneIds": subject["sceneIds"], "blockIds": ids}, "coverage": map[string]any{"readReceiptIds": receiptIDs, "omittedTargets": []string{}}, "criteria": []any{map[string]any{"criterion": "filmability", "outcome": outcome, "anchorIds": []string{ids[0]}, "explanation": "已核对固定候选的可拍行动"}}, "findings": findings, "resolvedFindingIds": resolved, "unresolved": []string{}}
			}
			result, _ := json.Marshal(map[string]any{"schemaVersion": 1, "taskType": kind, "inputDigest": digest, "payload": payload, "unresolved": []string{}})
			reply["content"] = string(result)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"id": fmt.Sprintf("local-drama-%d", n), "object": "chat.completion", "choices": []any{map[string]any{"index": 0, "message": reply, "finish_reason": "stop"}}, "usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 10}})
	}))
	defer supplier.Close()
	g := &gateway.Gateway{Text: gateway.Channel{Endpoint: supplier.URL + "/v1/chat/completions", Model: "drama-browser-local-fixture", APIKey: "synthetic-local-only", AllowHTTP: true}, Client: supplier.Client()}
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
	svc.SetDramaScriptAdopter(func(r *http.Request, p harness.ProductionPlan, a string, in data.DramaScriptAdoptionRequest) (domain.Result, error) {
		who, _ := Principal(r)
		return store.AdoptDramaCandidate(r.Context(), who, p.Scope.ProjectID, p.ID, a, in)
	}, func(r *http.Request, p harness.ProductionPlan, a, c string) (domain.Result, error) {
		who, _ := Principal(r)
		return store.ReadDramaCandidateAdoption(r.Context(), who, p.Scope.ProjectID, p.ID, a, c)
	})
	loadBrief := func(context.Context, harness.Scope) (domain.BriefInputSnapshot, error) {
		return domain.BriefInputSnapshot{BriefID: "local-fixture-brief", Revision: 1, Ready: true, Text: "独立隔离验收", Revisions: map[string]int64{"brief": 1}}, nil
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
	api.AllowedOrigins["http://127.0.0.1:5276"] = true
	listener, err := net.Listen("tcp", "127.0.0.1:8876")
	if err != nil {
		t.Fatal(err)
	}
	httpServer := &http.Server{Handler: api}
	go httpServer.Serve(listener)
	defer httpServer.Close()
	if err = os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	ready := filepath.Join(dir, "ready.json")
	stop := filepath.Join(dir, "stop")
	_ = os.Remove(stop)
	fixtureInfo, _ := json.Marshal(map[string]any{"api": "http://127.0.0.1:8876", "isolatedSchema": true, "supplier": "local-http-only", "schema": store.Pool.Config().ConnConfig.RuntimeParams["search_path"]})
	_ = os.WriteFile(ready, fixtureInfo, 0600)
	defer os.Remove(ready)
	t.Log("isolated real API fixture ready", ready)
	deadline := time.Now().Add(20 * time.Minute)
	for time.Now().Before(deadline) {
		if _, err = os.Stat(stop); err == nil {
			t.Logf("browser fixture complete: %d local supplier calls", calls.Load())
			return
		}
		rows, e := store.Pool.Query(ctx, `SELECT id FROM production_plans WHERE spec->'domainProfile'->>'kind'='drama-agents-v1' ORDER BY created_at`)
		if e != nil {
			t.Fatal(e)
		}
		plans := []string{}
		for rows.Next() {
			var id string
			_ = rows.Scan(&id)
			plans = append(plans, id)
		}
		rows.Close()
		for _, id := range plans {
			tick, e := a.ProductionReconcile(ctx, harness.ProductionTickInput{PlanID: id})
			if e != nil {
				continue
			}
			for _, d := range tick.Dispatch {
				if _, e = a.Repo.Transition(ctx, d.RunID, harness.Running, ""); e != nil {
					continue
				}
				for step := 1; step <= 8; step++ {
					out, e := a.ExecuteStep(ctx, harness.StepInput{RunID: d.RunID, Step: step})
					if e != nil {
						t.Log("fixture execution", e)
						break
					}
					if out.Outcome == "completed" {
						_, e = a.Repo.Transition(ctx, d.RunID, harness.Succeeded, "")
						if e == nil {
							_, e = a.ProductionFinish(ctx, d)
						}
						if e != nil {
							t.Log("fixture settle", e)
						}
						break
					}
					if out.Outcome != "continue" {
						t.Log("fixture input needed", out.Reason)
						break
					}
				}
			}
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatal("browser fixture timeout", strings.TrimSpace(dir))
}
