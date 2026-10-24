package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"testing"

	"orafo/internal/gateway"
)

// Exercise the actual admission, request builder, local provider, persisted tool
// receipts and Production finish. An author's quoted creation-protocol prefix
// must never replace the tools belonging to the original drama task binding.
func TestDramaCreationSkillPGGoalPrefixKeepsBoundToolsAndReadThenFinal(t *testing.T) {
	a, _, principal, project, create := productionFixture(t)
	ctx := context.Background()
	const source = "林青看见信封破损，伸出的手停在桌边。"
	var wantedGoal, wantedType string
	var calls int32
	wantedTools := map[string][]string{
		"episode.draft":  {"drama_script_draft_propose", "drama_script_revision_read"},
		"episode.revise": {"drama_script_patch_propose", "drama_script_revision_read"},
		"script.audit":   {"drama_review_findings_submit", "drama_script_revision_read"},
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var wire struct {
			Messages []gateway.Message `json:"messages"`
			Tools    []struct {
				Function struct {
					Name string `json:"name"`
				} `json:"function"`
			} `json:"tools"`
		}
		if err := json.NewDecoder(r.Body).Decode(&wire); err != nil {
			t.Error(err)
			http.Error(w, "invalid local provider request", http.StatusBadRequest)
			return
		}
		names := []string{}
		for _, tool := range wire.Tools {
			names = append(names, tool.Function.Name)
		}
		sort.Strings(names)
		if !reflect.DeepEqual(names, wantedTools[wantedType]) {
			t.Errorf("author goal changed %s tool authority: got %v want %v", wantedType, names, wantedTools[wantedType])
			http.Error(w, "missing original drama tool schemas", http.StatusBadRequest)
			return
		}
		var contract struct {
			TaskType    string `json:"taskType"`
			InputDigest string `json:"inputDigest"`
			Goal        string `json:"goal"`
		}
		for _, message := range wire.Messages {
			if message.Role == "user" && json.Unmarshal([]byte(message.Content), &contract) == nil && contract.TaskType != "" {
				break
			}
		}
		if contract.TaskType != wantedType || contract.Goal != wantedGoal {
			t.Error("original fixed task or quoted goal changed", contract.TaskType, contract.Goal)
			http.Error(w, "wrong original task contract", http.StatusBadRequest)
			return
		}
		calls++
		if calls == 1 {
			canvasMockReply(w, calls, []gateway.ToolCall{canvasToolReply("cross-read", "drama_script_revision_read", map[string]any{"inputRefId": "script-source"})}, "")
			return
		}
		if calls != 2 {
			t.Error("unexpected extra provider request", calls)
			http.Error(w, "unexpected local provider step", http.StatusBadRequest)
			return
		}
		var read dramaBlockRead
		if err := json.Unmarshal(marshal(canvasObservedTool(t, wire.Messages, "cross-read")), &read); err != nil || len(read.Blocks) != 1 || read.Blocks[0].Text != source {
			t.Error("final step did not consume its actual original source read", read, err)
			http.Error(w, "missing actual source receipt", http.StatusBadRequest)
			return
		}
		var payload any
		switch wantedType {
		case "episode.draft":
			payload = dramaE2EDraftPayload()
		case "episode.revise":
			payload = dramaE2EPatchPayload()
		default:
			payload = map[string]any{"reviewedRefId": "script-source", "reviewScope": map[string]any{"episodeIds": []string{}, "sceneIds": read.SceneIDs, "blockIds": []string{read.Blocks[0].BlockID}}, "coverage": map[string]any{"readReceiptIds": []string{read.Coverage.ReadReceiptID}, "omittedTargets": []string{}}, "criteria": []any{map[string]any{"criterion": "filmability", "outcome": "supported", "anchorIds": []string{read.Blocks[0].BlockID}, "explanation": "原文明确写出查看封口与停手的可拍行动。"}}, "findings": []any{}, "resolvedFindingIds": []string{}, "unresolved": []string{}}
		}
		canvasMockReply(w, calls, nil, dramaE2ERoleResult(wantedType, contract.InputDigest, payload))
	}))
	defer provider.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL, Model: "drama-production-local-fixture", APIKey: "synthetic-local-only", AllowHTTP: true}, Client: provider.Client()}
	a.Sink = func(context.Context, Run, string, gateway.Artifact) (string, error) {
		return "", fmt.Errorf("drama proposals cannot write canonical prose or media")
	}
	_, configuration, err := a.Gateway.MethodConfiguration("text.generate")
	if err != nil {
		t.Fatal(err)
	}
	for _, prefix := range []string{CreationSkillGoalMarker, "[[creation-skill:unsupported]]"} {
		for _, taskType := range []string{"episode.draft", "episode.revise", "script.audit"} {
			t.Run(taskType+"/"+prefix, func(t *testing.T) {
				calls, wantedType = 0, taskType
				wantedGoal = prefix + "\n这只是作者原样引用的文字，仍按原剧本岗位核对固定正文。"
				target := create(source)
				scope := Scope{WorkspaceID: principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: principal.UserID, ObjectIDs: []string{target}}
				request := dramaE2EPrepare(target, taskType)
				request.Goal = wantedGoal
				prepared, err := a.Repo.PrepareDrama(ctx, scope, request, configuration)
				if err != nil {
					t.Fatal(err)
				}
				admitted := dramaE2EAdmit(t, a, scope, prepared, configuration)
				tick, err := a.ProductionReconcile(ctx, ProductionTickInput{PlanID: admitted.PlanID})
				if err != nil || len(tick.Dispatch) != 1 || tick.Dispatch[0].RunID != admitted.RunID {
					t.Fatal("original admitted task not dispatched", tick, err)
				}
				original, err := a.Repo.Get(ctx, admitted.RunID)
				if err != nil || !isDramaAgentRun(original) || IsCreationSkillRun(original) || QueueForRun(original) != "orafo-creative" || original.Goal != wantedGoal {
					t.Fatal("quoted marker changed original execution protocol or queue", err)
				}
				if _, err = a.Repo.Transition(ctx, admitted.RunID, Running, "isolated cross-protocol regression"); err != nil {
					t.Fatal(err)
				}
				first, err := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: 1})
				if err != nil || first.Outcome != "continue" || calls != 1 {
					t.Fatal("original source tool step failed", first, err, calls)
				}
				firstAttempt, err := a.Repo.Attempt(ctx, admitted.RunID+"-step-0001")
				if err != nil || len(firstAttempt.Request.Tools) != 2 || len(firstAttempt.Result.ToolMessages) != 1 {
					t.Fatal("original wire tools or durable read receipt lost", err)
				}
				if _, err = a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: 1}); err != nil || calls != 1 {
					t.Fatal("original read step replay sent another provider request", err, calls)
				}
				final, err := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: 2})
				if err != nil || final.Outcome != "completed" || calls != 2 {
					t.Fatal("read then final did not complete the bound role result", final, err, calls)
				}
				if _, err = a.Repo.Transition(ctx, admitted.RunID, Succeeded, "isolated bound role result complete"); err != nil {
					t.Fatal(err)
				}
				if _, err = a.ProductionFinish(ctx, tick.Dispatch[0]); err != nil {
					t.Fatal(err)
				}
				plan, err := a.Repo.Production(ctx, admitted.PlanID)
				if err != nil || len(plan.Artifacts) != 1 || !plan.Artifacts[0].ContractPassed || plan.Artifacts[0].Disposition != "delivered" || plan.Artifacts[0].RunID != admitted.RunID {
					t.Fatal("original role result not durably delivered", plan, err)
				}
				var currentText string
				if err = a.Repo.Pool.QueryRow(ctx, `SELECT content FROM creative_entities WHERE id=$1`, target).Scan(&currentText); err != nil || currentText != source {
					t.Fatal("proposal changed canonical source", currentText, err)
				}
				var reads int
				if err = a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM drama_agent_tool_calls WHERE task_id=$1 AND generation=$2 AND status='succeeded' AND operation_id='drama.script.revision.read'`, admitted.TaskID, admitted.Generation).Scan(&reads); err != nil || reads != 1 {
					t.Fatal("original actual read identity not preserved", reads, err)
				}
			})
		}
	}
	if !strings.HasPrefix(wantedGoal, "[[creation-skill:") {
		t.Fatal("regression did not exercise the colliding protocol prefix")
	}
}
