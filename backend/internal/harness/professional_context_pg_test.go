package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync/atomic"
	"testing"

	"orafo/internal/domain"
	"orafo/internal/drama"
	"orafo/internal/gateway"
)

// These local protocol fixtures prove which confirmed bodies reached the
// actual supplier wire, not professional quality or user adoption.
func TestProfessionalContextPGAllRolesConsumeExactDoublePinsAndOriginalUsage(t *testing.T) {
	a, s, principal, project, create := productionFixture(t)
	a.DramaDeveloperAuthorize = professionalSyntheticDeveloper(principal)
	ctx := context.Background()
	fixtures := professionalPayloadFixtures(t)
	var calls atomic.Int32
	var currentRole, currentSource, currentMemory string
	meme := dramaKnowledgeGrant(t, s, principal)
	var stage int
	executed := 0
	var payload map[string]any
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Messages []gateway.Message `json:"messages"`
			Tools    []struct {
				Function struct{ Name string } `json:"function"`
			} `json:"tools"`
		}
		if r.URL.Path != "/v1/chat/completions" || json.NewDecoder(r.Body).Decode(&request) != nil {
			t.Error("unexpected local wire path or body", r.URL.Path)
			http.Error(w, "bad local wire", 400)
			return
		}
		var contract struct{ TaskType, RoleID, InputDigest string }
		professionalFound := false
		for _, message := range request.Messages {
			if message.Role == "system" && strings.Contains(message.Content, "岗位="+currentRole) {
				professionalFound = true
			}
			if message.Role == "user" {
				var candidate struct{ TaskType, RoleID, InputDigest string }
				if json.Unmarshal([]byte(message.Content), &candidate) == nil && candidate.TaskType != "" {
					contract = candidate
				}
			}
		}
		if contract.TaskType != "professional."+currentRole || contract.RoleID != currentRole || !domain.ValidSHA256(contract.InputDigest) || !professionalFound {
			t.Error("actual attempt did not consume the exact frozen professional contract", contract, currentRole)
			http.Error(w, "wrong frozen contract", 400)
			return
		}
		wire := string(marshal(request.Messages))
		if !strings.Contains(wire, currentMemory) || !strings.Contains(wire, meme.Summary) {
			t.Error("professional supplier wire did not contain both explicitly confirmed original bodies", currentRole, stage)
			http.Error(w, "missing confirmed context", 400)
			return
		}
		names := []string{}
		for _, tool := range request.Tools {
			names = append(names, tool.Function.Name)
		}
		sort.Strings(names)
		wanted := []string{"drama_professional_" + currentRole + "_submit", "drama_professional_input_read"}
		sort.Strings(wanted)
		if strings.Join(names, ",") != strings.Join(wanted, ",") {
			t.Error("wire gained another role or legacy tool", names, wanted)
			http.Error(w, "wrong tools", 400)
			return
		}
		n := calls.Add(1)
		stage++
		switch stage {
		case 1:
			canvasMockReply(w, n, []gateway.ToolCall{canvasToolReply("professional-read", "drama_professional_input_read", map[string]any{"inputRefId": "professional-source"})}, "")
		case 2:
			read := canvasObservedTool(t, request.Messages, "professional-read")
			var actual professionalRead
			if json.Unmarshal(marshal(read), &actual) != nil || actual.InputRefID != "professional-source" || !actual.Coverage.Complete || actual.Coverage.ReadReceiptID == "" || !strings.Contains(string(actual.Data), currentSource) {
				t.Error("submit step did not consume the actual fixed source read", read)
				http.Error(w, "missing real read", 400)
				return
			}
			payload = fixtures[currentRole]
			payload["evidence"] = map[string]any{"sourceRefIds": []string{actual.InputRefID}, "readReceiptIds": []string{actual.Coverage.ReadReceiptID}}
			if err := drama.ValidatePayload(contract.TaskType, []byte(dramaE2ERoleResult(contract.TaskType, contract.InputDigest, payload))); err != nil {
				t.Error("handwritten professional payload invalid", currentRole, err)
				http.Error(w, "invalid fixture", 400)
				return
			}
			canvasMockReply(w, n, []gateway.ToolCall{canvasToolReply("professional-submit", "drama_professional_"+currentRole+"_submit", map[string]any{"expectedInputDigest": contract.InputDigest, "payload": payload, "replacesProposalId": nil})}, "")
		case 3:
			submission := canvasObservedTool(t, request.Messages, "professional-submit")
			definition, _ := drama.ProfessionalTask(contract.TaskType)
			if submission["notApplied"] != true || submission["proposalRefId"] == nil || submission["inputDigest"] != contract.InputDigest || submission["outputType"] != definition.OutputType {
				t.Error("final step lacks the actual durable typed submission", submission)
				http.Error(w, "missing submission", 400)
				return
			}
			canvasMockReply(w, n, nil, dramaE2ERoleResult(contract.TaskType, contract.InputDigest, payload))
		default:
			t.Error("unexpected additional professional model step", stage)
			http.Error(w, "unexpected extra step", 500)
		}
	}))
	defer provider.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL + "/v1/chat/completions", Model: "professional-local-fixture", APIKey: "loopback-fixture-only", AllowHTTP: true}, Client: provider.Client()}
	a.Sink = func(context.Context, Run, string, gateway.Artifact) (string, error) {
		return "", fmt.Errorf("professional text must not produce media or change canonical source")
	}
	_, configuration, err := a.Gateway.MethodConfiguration("text.generate")
	if err != nil {
		t.Fatal(err)
	}
	for _, definition := range drama.ProfessionalTasks() {
		t.Run(definition.RoleID, func(t *testing.T) {
			executed++
			currentRole, currentSource, stage = definition.RoleID, "逐岗完整固定来源，岗位="+definition.RoleID+"。原文和对象状态不得由提案覆盖。", 0
			beforeCalls := calls.Load()
			ref := professionalContextPublish(t, s, principal, currentRole)
			target := create(currentSource)
			scope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, target)
			currentMemory = "PROFESSIONAL-MEMORY-CANARY-" + currentRole
			note, memoryPreview, knowledgePreview := professionalContextSelect(t, a, scope, target, definition.TaskType, currentMemory, meme)
			in := dramaE2EPrepare(target, definition.TaskType)
			in.Goal, in.MemoryRetrieval, in.KnowledgePreview = "tone", &memoryPreview.Selection.Pin, &knowledgePreview.Selection.Pin
			prepared, err := a.Repo.PrepareDrama(ctx, scope, in, configuration)
			if err != nil || prepared.CreativeTeam == nil || prepared.CreativeTeam.Legacy || prepared.CreativeTeam.DefinitionRef == nil || *prepared.CreativeTeam.DefinitionRef != ref || prepared.CreativeTeam.RecipeRef != nil {
				t.Fatal("prepare did not freeze explicit standalone professional definition", prepared, err)
			}
			if len(prepared.MemorySelections) != 1 || len(prepared.KnowledgeSelections) != 1 || strings.Contains(string(marshal(prepared)), currentMemory) || strings.Contains(string(marshal(prepared)), meme.Summary) {
				t.Fatal("professional prepare must persist both exact metadata pins without a second prose copy")
			}
			admitted := dramaE2EAdmit(t, a, scope, prepared, configuration)
			tick, err := a.ProductionReconcile(ctx, ProductionTickInput{PlanID: admitted.PlanID})
			if err != nil || len(tick.Dispatch) != 1 || tick.Dispatch[0].RunID != admitted.RunID || tick.Dispatch[0].ExecutionKind != "creative-run" {
				t.Fatal("not original Production dispatch", tick, err)
			}
			if _, err = a.Repo.Transition(ctx, admitted.RunID, Running, "isolated professional protocol fixture"); err != nil {
				t.Fatal(err)
			}
			for step := 1; step <= 3; step++ {
				result, err := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: step})
				want := "continue"
				if step == 3 {
					want = "completed"
				}
				if err != nil || result.Outcome != want {
					t.Fatalf("real professional step %d: %+v %v", step, result, err)
				}
				a.Repo = NewRepository(a.Repo.Pool)
				if replay, err := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: step}); err != nil || replay.Outcome != want || calls.Load()-beforeCalls != int32(step) {
					t.Fatal("original step replay changed identity or redispatched", step, replay, err, calls.Load()-beforeCalls)
				}
			}
			professionalContextAssertUsage(t, a, scope, admitted, note.MemoryID, memoryPreview.Selection.Pin, meme.ID, knowledgePreview.Selection.Pin, 3)
			run, err := a.Repo.Get(ctx, admitted.RunID)
			if err != nil {
				t.Fatal(err)
			}
			final, err := a.Repo.DramaFinalResult(ctx, run)
			if err != nil || !dramaJSONEqual(final, []byte(dramaE2ERoleResult(definition.TaskType, prepared.InputDigest, payload))) || !dramaJSONEqual(final, []byte(run.Result.Text)) {
				t.Fatal("original final result not persisted exactly", string(final), err)
			}
			var submitted []byte
			var toolCalls, attempts int
			if err = s.Pool.QueryRow(ctx, `SELECT payload FROM drama_agent_proposals WHERE task_id=$1 AND generation=$2 AND operation_id=$3`, admitted.TaskID, admitted.Generation, "drama.professional."+currentRole+".submit").Scan(&submitted); err != nil || !dramaJSONEqual(submitted, marshal(payload)) {
				t.Fatal("typed submitted payload differs from final", err)
			}
			if err = s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM drama_agent_tool_calls WHERE task_id=$1 AND generation=$2 AND status='succeeded'),(SELECT count(*) FROM runtime_attempts WHERE run_id=$3 AND status='succeeded')`, admitted.TaskID, admitted.Generation, admitted.RunID).Scan(&toolCalls, &attempts); err != nil || toolCalls != 2 || attempts != 3 {
				t.Fatal("read/submit did not originate in three real model attempts", toolCalls, attempts, err)
			}
			if _, err = a.Repo.Transition(ctx, admitted.RunID, Succeeded, "original professional final complete"); err != nil {
				t.Fatal(err)
			}
			if _, err = a.ProductionFinish(ctx, tick.Dispatch[0]); err != nil {
				t.Fatal(err)
			}
			plan, err := a.Repo.Production(ctx, admitted.PlanID)
			if err != nil || len(plan.Artifacts) != 1 || !plan.Artifacts[0].ContractPassed || plan.Artifacts[0].Disposition != "delivered" || plan.Artifacts[0].RunID != admitted.RunID || plan.Tasks[0].State != "delivered" || !dramaJSONEqual(marshal(plan.Artifacts[0].Report), final) {
				t.Fatal("typed original professional result not delivered", plan, err)
			}
			var source string
			if err = s.Pool.QueryRow(ctx, `SELECT content FROM creative_entities WHERE id=$1`, target).Scan(&source); err != nil || source != currentSource {
				t.Fatal("professional proposal changed canonical source", source, err)
			}
			if currentRole == "producer" {
				originalArtifact := plan.Artifacts[0]
				for _, action := range []string{"pause", "resume", "accept"} {
					dramaGuardEnqueueControl(t, a, admitted.PlanID, admitted.TaskID, action)
					dramaGuardApplyControls(t, a, admitted.PlanID)
					task, err := a.Repo.ProductionTask(ctx, admitted.TaskID)
					wanted := map[string]string{"pause": "paused", "resume": "delivered", "accept": "accepted"}[action]
					if err != nil || task.State != wanted || task.RunID != admitted.RunID || task.Generation != admitted.Generation {
						t.Fatal("professional control replaced original task or miscompared unchanged source", action, task.State, err)
					}
					controlled, err := a.Repo.Production(ctx, admitted.PlanID)
					if err != nil || len(controlled.Artifacts) != 1 || controlled.Artifacts[0].ID != originalArtifact.ID || !dramaJSONEqual(marshal(controlled.Artifacts[0].Report), marshal(originalArtifact.Report)) || calls.Load()-beforeCalls != 3 {
						t.Fatal("professional control changed original artifact or redispatched", action, err, calls.Load()-beforeCalls)
					}
				}
				if err := s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_attempts WHERE run_id=$1),(SELECT content FROM creative_entities WHERE id=$2)`, admitted.RunID, target).Scan(&attempts, &source); err != nil || attempts != 3 || source != currentSource {
					t.Fatal("professional pause/resume/accept changed source or original attempt count", attempts, source, err)
				}
			}
		})
	}
	if calls.Load() != int32(executed*3) {
		t.Fatalf("each selected role must make exactly three local wire attempts: %d roles, %d calls", executed, calls.Load())
	}
	var legacyFindings int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM drama_agent_findings`).Scan(&legacyFindings); err != nil || legacyFindings != 0 {
		t.Fatal("standalone professional reports entered the legacy short-drama finding materializer", legacyFindings, err)
	}
	t.Logf("%d roles completed real read→submit→final→delivered artifact with %d local wire attempts", executed, calls.Load())
}
