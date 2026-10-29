package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/drama"
	"orafo/internal/gateway"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
)

func recipeRuntimePublish(t *testing.T, s *data.Store, p data.Principal, recipe creativeteam.Recipe, head, activation int64) creativeteam.Ref {
	t.Helper()
	ctx := context.Background()
	saved, err := s.SaveCreativeTeamDocument(ctx, p, creativeteam.SaveInput{CommandID: domain.ID(), Kind: creativeteam.RecipeKind, Key: recipe.WorkType, ExpectedRevision: head, Document: marshal(recipe)})
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"validate", "stage", "activate"} {
		if _, err = s.ActCreativeTeamDocument(ctx, p, creativeteam.RecipeKind, recipe.WorkType, creativeteam.ActionInput{CommandID: domain.ID(), Action: action, Revision: saved.Ref.Revision, Digest: saved.Ref.Digest, ExpectedActivationRevision: activation}); err != nil {
			t.Fatal(action, err)
		}
	}
	return saved.Ref
}
func TestCreativeTeamRecipesPGAllEightSlotsRealReadSubmitFinalAndArtifact(t *testing.T) {
	a, s, principal, project, create := productionFixture(t)
	a.DramaDeveloperAuthorize = professionalSyntheticDeveloper(principal)
	ctx := context.Background()
	fixtures := professionalPayloadFixtures(t)
	var calls atomic.Int32
	var currentRole, currentSource string
	var expectedRecipe, expectedDefinition creativeteam.Ref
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
		var contract struct {
			TaskType, RoleID, InputDigest     string
			AgentDefinitionRef, TeamRecipeRef *creativeteam.Ref
		}
		professionalFound := false
		for _, message := range request.Messages {
			if message.Role == "system" && strings.Contains(message.Content, "岗位="+currentRole) {
				professionalFound = !strings.Contains(message.Content, "NEW_ACTIVE_SHOULD_NOT_BE_SENT")
			}
			if message.Role == "user" {
				var candidate struct {
					TaskType, RoleID, InputDigest     string
					AgentDefinitionRef, TeamRecipeRef *creativeteam.Ref
				}
				if json.Unmarshal([]byte(message.Content), &candidate) == nil && candidate.TaskType != "" {
					contract = candidate
				}
			}
		}
		if contract.TaskType != "professional."+currentRole || contract.RoleID != currentRole || !domain.ValidSHA256(contract.InputDigest) || !professionalFound || contract.TeamRecipeRef == nil || *contract.TeamRecipeRef != expectedRecipe || contract.AgentDefinitionRef == nil || *contract.AgentDefinitionRef != expectedDefinition {
			t.Error("actual attempt did not consume the exact frozen professional contract", contract, currentRole)
			http.Error(w, "wrong frozen contract", 400)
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
	refs := map[string]creativeteam.Ref{}
	for _, definition := range drama.ProfessionalTasks() {
		refs[definition.RoleID] = creativeTeamTestPublish(t, s, principal, creativeTeamTestDefinition(definition.RoleID, "固定专业版本，仅根据本次来源提出待审文字建议。岗位="+definition.RoleID), 0, 0)
	}
	recipes := creativeteam.Catalog().RecipeTemplates
	recipeRefs := map[string]creativeteam.Ref{}
	for i := range recipes {
		for j := range recipes[i].Slots {
			recipes[i].Slots[j].DefinitionRef = refs[recipes[i].Slots[j].PersonaID]
		}
		recipeRefs[recipes[i].WorkType] = recipeRuntimePublish(t, s, principal, recipes[i], 0, 0)
	}
	for _, definition := range drama.ProfessionalTasks() {
		creativeTeamTestPublish(t, s, principal, creativeTeamTestDefinition(definition.RoleID, "NEW_ACTIVE_SHOULD_NOT_BE_SENT 岗位="+definition.RoleID), 1, 1)
	}
	for _, recipe := range recipes {
		definition, ok := drama.ProfessionalTaskForRole(recipe.Slots[0].PersonaID)
		if !ok {
			t.Fatal("template slot not registered")
		}
		t.Run(recipe.WorkType, func(t *testing.T) {
			executed++
			currentRole, currentSource, stage = definition.RoleID, "逐岗完整固定来源，岗位="+definition.RoleID+"。原文和对象状态不得由提案覆盖。", 0
			beforeCalls := calls.Load()
			ref := refs[currentRole]
			expectedRecipe, expectedDefinition = recipeRefs[recipe.WorkType], ref
			target := create(currentSource)
			scope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, target)
			request := dramaE2EPrepare(target, definition.TaskType)
			request.TeamRecipeSelection = &creativeteam.RuntimeSelection{RecipeRef: expectedRecipe, SlotID: recipe.Slots[0].SlotID}
			prepared, err := a.Repo.PrepareDrama(ctx, scope, request, configuration)
			if err != nil || prepared.CreativeTeam == nil || prepared.CreativeTeam.Legacy || prepared.CreativeTeam.DefinitionRef == nil || *prepared.CreativeTeam.DefinitionRef != ref || prepared.CreativeTeam.RecipeRef == nil || *prepared.CreativeTeam.RecipeRef != expectedRecipe || prepared.CreativeTeam.SlotID != recipe.Slots[0].SlotID {
				t.Fatal("prepare did not freeze explicit standalone professional definition", prepared, err)
			}
			admitted := dramaE2EAdmit(t, a, scope, prepared, configuration)
			// Moving the active recipe after admission must not reinterpret the
			// original Run; every wire contract below still names the old ref.
			nextRecipe := recipe
			nextRecipe.Description += " Only future preparations use this revision."
			recipeRuntimePublish(t, s, principal, nextRecipe, 1, 1)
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
	if executed != 8 || calls.Load() != int32(executed*3) {
		t.Fatalf("each selected role must make exactly three local wire attempts: %d roles, %d calls", executed, calls.Load())
	}
	var legacyFindings int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM drama_agent_findings`).Scan(&legacyFindings); err != nil || legacyFindings != 0 {
		t.Fatal("standalone professional reports entered the legacy short-drama finding materializer", legacyFindings, err)
	}
	t.Logf("%d roles completed real read→submit→final→delivered artifact with %d local wire attempts", executed, calls.Load())
}

func recipeRuntimeSetup(t *testing.T, s *data.Store, p data.Principal, key string) (creativeteam.Recipe, creativeteam.Ref) {
	t.Helper()
	for _, r := range creativeteam.Catalog().RecipeTemplates {
		if r.WorkType == key {
			for i := range r.Slots {
				role := r.Slots[i].PersonaID
				r.Slots[i].DefinitionRef = creativeTeamTestPublish(t, s, p, creativeTeamTestDefinition(role, "固定团队定义，岗位="+role), 0, 0)
			}
			return r, recipeRuntimePublish(t, s, p, r, 0, 0)
		}
	}
	t.Fatal("unknown recipe")
	return creativeteam.Recipe{}, creativeteam.Ref{}
}
func TestCreativeTeamRecipePGStaleSelectionAndDisableDuringMeterNeverDispatch(t *testing.T) {
	a, s, p, project, create := productionFixture(t)
	a.DramaDeveloperAuthorize = professionalSyntheticDeveloper(p)
	ctx := context.Background()
	target := create("原文字来源不改变。")
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); http.Error(w, "must not dispatch", 500) }))
	defer provider.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL + "/v1/chat/completions", Model: "professional-local-fixture", APIKey: "loopback-fixture-only", AllowHTTP: true}, Client: provider.Client()}
	_, config, err := a.Gateway.MethodConfiguration("text.generate")
	if err != nil {
		t.Fatal(err)
	}
	recipe, ref := recipeRuntimeSetup(t, s, p, "novel")
	scope := dramaGuardScope(a, p.WorkspaceID, project.ID, project.BranchID, p.UserID, target)
	request := dramaE2EPrepare(target, "professional.head_writer")
	request.TeamRecipeSelection = &creativeteam.RuntimeSelection{RecipeRef: ref, SlotID: recipe.Slots[0].SlotID}
	policy, err := a.Repo.DramaPreparePolicy(ctx, scope, target, request.TaskType, request.TeamRecipeSelection)
	if err != nil || policy.SlotID != request.TeamRecipeSelection.SlotID || policy.RecipeRef == nil || *policy.RecipeRef != ref {
		t.Fatal("policy missed explicit slot", policy, err)
	}
	request.ExpectedPolicyDigest = policy.PolicyDigest
	prepared, err := a.Repo.PrepareDrama(ctx, scope, request, config)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []creativeteam.RuntimeSelection{{RecipeRef: ref, SlotID: "missing"}, {RecipeRef: ref, SlotID: "script_reviewer"}, {RecipeRef: creativeteam.Ref{Kind: creativeteam.RecipeKind, ID: ref.ID, Revision: ref.Revision, Digest: strings.Repeat("0", 64)}, SlotID: recipe.Slots[0].SlotID}} {
		input := dramaE2EPrepare(target, request.TaskType)
		input.TeamRecipeSelection = &bad
		if _, e := a.Repo.PrepareDrama(ctx, scope, input, config); e == nil {
			t.Fatal("invalid fixed selection silently fell back", bad)
		}
	}
	recipe.Description += " 新配方修订。"
	ref2 := recipeRuntimePublish(t, s, p, recipe, 1, 1)
	if _, err = a.Repo.AdmitDrama(ctx, scope, DramaAdmitRequest{CommandID: domain.ID(), PrepareCommandID: prepared.CommandID, ExpectedInputDigest: prepared.InputDigest, ApproveTextCalls: 3, ApproveOutputTokensPerCall: 1024}, config); err == nil {
		t.Fatal("stale recipe preparation admitted")
	}
	input := dramaE2EPrepare(target, request.TaskType)
	input.TeamRecipeSelection = &creativeteam.RuntimeSelection{RecipeRef: ref2, SlotID: recipe.Slots[0].SlotID}
	fresh, err := a.Repo.PrepareDrama(ctx, scope, input, config)
	if err != nil {
		t.Fatal(err)
	}
	admitted := dramaE2EAdmit(t, a, scope, fresh, config)
	a.Meter = &councilRevokingMeter{revoke: func() {
		if _, e := s.ActCreativeTeamDocument(ctx, p, creativeteam.RecipeKind, ref2.ID, creativeteam.ActionInput{CommandID: domain.ID(), Action: "disable", Revision: ref2.Revision, Digest: ref2.Digest, ExpectedActivationRevision: 2}); e != nil {
			t.Fatal(e)
		}
	}}
	if _, err = a.Repo.Transition(ctx, admitted.RunID, Running, "recipe stop guard"); err != nil {
		t.Fatal(err)
	}
	step, err := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: 1})
	if err != nil || step.Outcome != "failed" || calls.Load() != 0 {
		t.Fatal("disabled recipe reached provider", step, err, calls.Load())
	}
	attempt, err := a.Repo.Attempt(ctx, admitted.RunID+"-step-0001")
	if err != nil || attempt.Error == nil || attempt.Error.Certainty != "not_dispatched" {
		t.Fatal("stop lost original attempt certainty", attempt, err)
	}
}
func TestCreativeTeamRecipePGDisabledRecipeRecoversOriginalUnknown(t *testing.T) {
	a, s, principal, project, create := productionFixture(t)
	a.DramaDeveloperAuthorize = professionalSyntheticDeveloper(principal)
	ctx := context.Background()
	target := create("本请求未知后只能沿原Run与attempt恢复。")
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
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL + "/v1/chat/completions", Model: "professional-local-fixture", APIKey: "loopback-fixture-only", AllowHTTP: true}, Client: provider.Client()}
	_, configuration, err := a.Gateway.MethodConfiguration("text.generate")
	if err != nil {
		t.Fatal(err)
	}
	recipe, ref := recipeRuntimeSetup(t, s, principal, "novel")
	scope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, target)
	input := dramaE2EPrepare(target, "professional.head_writer")
	input.TeamRecipeSelection = &creativeteam.RuntimeSelection{RecipeRef: ref, SlotID: recipe.Slots[0].SlotID}
	prepared, err := a.Repo.PrepareDrama(ctx, scope, input, configuration)
	if err != nil {
		t.Fatal(err)
	}
	admitted := dramaE2EAdmit(t, a, scope, prepared, configuration)
	if _, err = a.Repo.Transition(ctx, admitted.RunID, Running, "isolated original unknown fixture"); err != nil {
		t.Fatal(err)
	}
	result, err := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: 1})
	if err != nil || result.Outcome != "unknown_outcome" || calls.Load() != 1 {
		t.Fatal("local dropped reply did not retain original unknown", result, err, calls.Load())
	}
	before, err := a.Repo.Attempt(ctx, admitted.RunID+"-step-0001")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ActCreativeTeamDocument(ctx, principal, creativeteam.RecipeKind, ref.ID, creativeteam.ActionInput{CommandID: domain.ID(), Action: "disable", Revision: ref.Revision, Digest: ref.Digest, ExpectedActivationRevision: 1}); err != nil {
		t.Fatal(err)
	}
	a.Repo = NewRepository(a.Repo.Pool)
	// A new dispatch gate cannot erase the already unknown original attempt.
	a.DramaDeveloperAuthorize = nil
	replayed, err := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: 1})
	if err != nil || replayed.Outcome != "unknown_outcome" || calls.Load() != 1 {
		t.Fatal("stopping professional role changed original unknown or redispatched", replayed, err, calls.Load())
	}
	after, err := a.Repo.Attempt(ctx, before.OperationID)
	if err != nil || dramaHash(before) != dramaHash(after) {
		t.Fatal("original unknown attempt changed", err)
	}
	var attempts, proposals int
	if err = s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_attempts WHERE run_id=$1),(SELECT count(*) FROM drama_agent_proposals WHERE task_id=$2)`, admitted.RunID, admitted.TaskID).Scan(&attempts, &proposals); err != nil || attempts != 1 || proposals != 0 {
		t.Fatal("unknown acquired replacement attempt or result", attempts, proposals, err)
	}
}
