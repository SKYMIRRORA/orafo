package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/drama"
	"orafo/internal/gateway"
)

func professionalPayloadFixtures(t *testing.T) map[string]map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "drama", "testdata", "professional_payloads.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixtures map[string]map[string]any
	if err = json.Unmarshal(raw, &fixtures); err != nil || len(fixtures) != 36 {
		t.Fatalf("handwritten professional fixture coverage: %d %v", len(fixtures), err)
	}
	return fixtures
}

func professionalPublish(t *testing.T, s *data.Store, p data.Principal, role string) creativeteam.Ref {
	t.Helper()
	d := creativeTeamTestDefinition(role, "固定专业版本，仅根据本次来源提出待审文字建议。岗位="+role)
	task, err := drama.Task("professional." + role)
	if err != nil {
		t.Fatal(err)
	}
	d.OperationIDs = append([]string(nil), task.OperationIDs...)
	return creativeTeamTestPublish(t, s, p, d, 0, 0)
}

func professionalSyntheticDeveloper(principal data.Principal) ProjectAccess {
	return func(_ context.Context, workspace, actor, _ string) error {
		if workspace != principal.WorkspaceID || actor != principal.UserID {
			return &RuntimeError{"AUTH_REVOKED", "synthetic developer authorization belongs only to this isolated principal"}
		}
		return nil
	}
}

// All dispatches use a real local HTTP model attempt, original durable tools,
// and ordinary Production settlement. The hand-written text is a protocol
// fixture; it does not establish professional quality or media observation.
func TestDramaProfessionalPGAllRolesRealReadSubmitFinalAndArtifact(t *testing.T) {
	a, s, principal, project, create := productionFixture(t)
	a.DramaDeveloperAuthorize = professionalSyntheticDeveloper(principal)
	ctx := context.Background()
	fixtures := professionalPayloadFixtures(t)
	var calls atomic.Int32
	var currentRole, currentSource string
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
			ref := professionalPublish(t, s, principal, currentRole)
			target := create(currentSource)
			scope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, target)
			prepared, err := a.Repo.PrepareDrama(ctx, scope, dramaE2EPrepare(target, definition.TaskType), configuration)
			if err != nil || prepared.CreativeTeam == nil || prepared.CreativeTeam.Legacy || prepared.CreativeTeam.DefinitionRef == nil || *prepared.CreativeTeam.DefinitionRef != ref || prepared.CreativeTeam.RecipeRef != nil {
				t.Fatal("prepare did not freeze explicit standalone professional definition", prepared, err)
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

func TestDramaProfessionalPGControlGuardsNeverDispatch(t *testing.T) {
	for _, mode := range []string{"no explicit configuration", "disable before prepare", "wrong project", "other actor", "source changed before admit", "disable before admit", "disable before send", "disable during meter", "revoke during meter", "missing developer callback", "developer revoked during meter"} {
		t.Run(mode, func(t *testing.T) {
			a, s, principal, project, create := productionFixture(t)
			var developerAllowed atomic.Bool
			developerAllowed.Store(true)
			a.DramaDeveloperAuthorize = func(_ context.Context, workspace, actor, _ string) error {
				if !developerAllowed.Load() || workspace != principal.WorkspaceID || actor != principal.UserID {
					return &RuntimeError{"AUTH_REVOKED", "synthetic developer permission revoked; owner membership remains"}
				}
				return nil
			}
			if mode == "missing developer callback" {
				a.DramaDeveloperAuthorize = nil
			}
			ctx := context.Background()
			target := create("本次完整来源应保持不变。")
			scope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, target)
			var calls atomic.Int32
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				http.Error(w, "guard must prevent this local dispatch", 500)
			}))
			defer provider.Close()
			// A registered price lets Meter reach ReserveProvider. The endpoint
			// remains this test's loopback server and can never reach a supplier.
			a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL + "/v1/chat/completions", Model: "MiniMax-M3", APIKey: "loopback-fixture-only", AllowHTTP: true}, Client: provider.Client()}
			_, configuration, err := a.Gateway.MethodConfiguration("text.generate")
			if err != nil {
				t.Fatal(err)
			}
			var ref creativeteam.Ref
			if mode != "no explicit configuration" {
				ref = professionalPublish(t, s, principal, "episode_writer")
			}
			disable := func() {
				t.Helper()
				if _, err := s.ActCreativeTeamDocument(ctx, principal, creativeteam.DefinitionKind, ref.ID, creativeteam.ActionInput{CommandID: uuid.NewString(), Action: "disable", Revision: ref.Revision, Digest: ref.Digest, ExpectedActivationRevision: 1}); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "disable before prepare" {
				disable()
			}
			if mode == "wrong project" {
				other, err := s.CreateProject(ctx, principal, "另一工程", "blank", "")
				if err != nil {
					t.Fatal(err)
				}
				scope.ProjectID, scope.BranchID = other.ID, other.BranchID
			}
			if mode == "other actor" {
				scope.ActorID = uuid.NewString()
			}
			prepared, err := a.Repo.PrepareDrama(ctx, scope, dramaE2EPrepare(target, "professional.episode_writer"), configuration)
			if mode == "no explicit configuration" || mode == "disable before prepare" || mode == "wrong project" || mode == "other actor" {
				if err == nil {
					t.Fatal("unauthorized professional preparation succeeded", mode, prepared)
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				if mode == "source changed before admit" {
					_, err = s.Execute(ctx, principal, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), Type: "entity.update", SchemaVersion: 1, WorkspaceID: principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: principal.UserID}, Scope: domain.Scope{EntityIDs: []string{target}}, ExpectedRevisions: map[string]int64{target: 1}, Payload: marshal(domain.Row{"id": target, "content": "准备之后明确修改的来源。"})})
					if err != nil {
						t.Fatal(err)
					}
				}
				if mode == "disable before admit" {
					disable()
				}
				admitted, err := a.Repo.AdmitDrama(ctx, scope, DramaAdmitRequest{CommandID: uuid.NewString(), PrepareCommandID: prepared.CommandID, ExpectedInputDigest: prepared.InputDigest, ApproveTextCalls: 3, ApproveOutputTokensPerCall: 1024}, configuration)
				if mode == "source changed before admit" || mode == "disable before admit" {
					if err == nil {
						t.Fatal("changed preparation was admitted", mode, admitted)
					}
				} else {
					if err != nil {
						t.Fatal(err)
					}
					var meter *councilRevokingMeter
					meterTriggered := false
					if mode == "disable before send" {
						disable()
					}
					if mode == "disable during meter" {
						meter = &councilRevokingMeter{revoke: func() { meterTriggered = true; disable() }}
					}
					if mode == "revoke during meter" {
						meter = &councilRevokingMeter{revoke: func() {
							meterTriggered = true
							if _, err := s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, principal.WorkspaceID, principal.UserID); err != nil {
								t.Fatal(err)
							}
						}}
					}
					if mode == "developer revoked during meter" {
						meter = &councilRevokingMeter{revoke: func() { meterTriggered = true; developerAllowed.Store(false) }}
					}
					if meter != nil {
						a.Meter = meter
					}
					if _, err = a.Repo.Transition(ctx, admitted.RunID, Running, "isolated professional guard fixture"); err != nil {
						t.Fatal(err)
					}
					result, err := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: 1})
					wanted := "failed"
					if mode == "disable before send" {
						wanted = "requires_input"
					}
					if err != nil || result.Outcome != wanted || calls.Load() != 0 {
						t.Fatal("professional final guard dispatched", mode, result, err, calls.Load())
					}
					if mode == "disable during meter" || mode == "revoke during meter" || mode == "developer revoked during meter" || mode == "missing developer callback" {
						attempt, err := a.Repo.Attempt(ctx, admitted.RunID+"-step-0001")
						if err != nil || attempt.Status != "failed" || attempt.Error == nil || attempt.Error.Certainty != "not_dispatched" {
							t.Fatal("post-Meter gate lost original no-dispatch receipt", attempt, err)
						}
						if strings.EqualFold(attempt.Error.Code, "price_unavailable") {
							t.Fatal("price preflight cannot stand in for the post-Meter dispatch gate", attempt.Error)
						}
						if mode == "developer revoked during meter" || mode == "missing developer callback" || mode == "revoke during meter" {
							if attempt.Error.Code != "AUTH_REVOKED" {
								t.Fatal("dispatch denial was not the intended current authority check", mode, attempt.Error)
							}
						}
						if mode == "disable during meter" && (attempt.Error.Code != "GENERATION_NOT_ADMITTED" || !strings.Contains(attempt.Error.Message, "原固定团队配置已停用")) {
							t.Fatal("dispatch denial was not the explicitly stopped original definition", attempt.Error)
						}
					}
					if meter != nil && (!meterTriggered || meter.released != 1 || meter.ended != 1) {
						t.Fatal("post-Meter case never entered and released the actual Meter reservation", mode, meterTriggered, meter.released, meter.ended)
					}
					if mode == "developer revoked during meter" {
						if developerAllowed.Load() {
							t.Fatal("synthetic developer authorization was never revoked inside Meter")
						}
						var membershipEnabled bool
						if err := s.Pool.QueryRow(ctx, `SELECT disabled_at IS NULL FROM memberships WHERE workspace_id=$1 AND user_id=$2`, principal.WorkspaceID, principal.UserID).Scan(&membershipEnabled); err != nil || !membershipEnabled {
							t.Fatal("developer revocation test changed ordinary membership", membershipEnabled, err)
						}
					}
				}
			}
			if calls.Load() != 0 {
				t.Fatal("control-only negative case made a model call", calls.Load())
			}
			var proposals int
			if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM drama_agent_proposals`).Scan(&proposals); err != nil || proposals != 0 {
				t.Fatal("guard created a professional proposal", proposals, err)
			}
		})
	}
}

func TestDramaProfessionalPGDisabledRoleRecoversOriginalUnknown(t *testing.T) {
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
	ref := professionalPublish(t, s, principal, "episode_writer")
	scope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, target)
	prepared, err := a.Repo.PrepareDrama(ctx, scope, dramaE2EPrepare(target, "professional.episode_writer"), configuration)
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
	if _, err = s.ActCreativeTeamDocument(ctx, principal, creativeteam.DefinitionKind, ref.ID, creativeteam.ActionInput{CommandID: uuid.NewString(), Action: "disable", Revision: ref.Revision, Digest: ref.Digest, ExpectedActivationRevision: 1}); err != nil {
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

func TestDramaProfessionalPGRejectsFabricatedEvidenceAndUnsubmittedFinal(t *testing.T) {
	a, s, principal, project, create := productionFixture(t)
	a.DramaDeveloperAuthorize = professionalSyntheticDeveloper(principal)
	ctx := context.Background()
	professionalPublish(t, s, principal, "episode_writer")
	professionalPublish(t, s, principal, "source_analyst")
	professionalPublish(t, s, principal, "continuity")
	fixtures := professionalPayloadFixtures(t)
	for _, mode := range []string{"fabricated read receipt", "wrong input digest", "final without submission", "final differs from submission", "nested sourceRefId", "nested sourceRefIds"} {
		t.Run(mode, func(t *testing.T) {
			role := "episode_writer"
			if mode == "nested sourceRefId" {
				role = "source_analyst"
			}
			if mode == "nested sourceRefIds" {
				role = "continuity"
			}
			taskType, submitOperation := "professional."+role, "drama.professional."+role+".submit"
			var payload map[string]any
			if err := json.Unmarshal(marshal(fixtures[role]), &payload); err != nil {
				t.Fatal(err)
			}
			var calls atomic.Int32
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var request struct{ Messages []gateway.Message }
				if json.NewDecoder(r.Body).Decode(&request) != nil {
					http.Error(w, "invalid wire", 400)
					return
				}
				digest := ""
				for _, message := range request.Messages {
					var contract struct{ TaskType, InputDigest string }
					if message.Role == "user" && json.Unmarshal([]byte(message.Content), &contract) == nil && contract.TaskType == taskType {
						digest = contract.InputDigest
					}
				}
				n := calls.Add(1)
				switch n {
				case 1:
					canvasMockReply(w, n, []gateway.ToolCall{canvasToolReply("professional-read", "drama_professional_input_read", map[string]any{"inputRefId": "professional-source"})}, "")
				case 2:
					var actual professionalRead
					if err := json.Unmarshal(marshal(canvasObservedTool(t, request.Messages, "professional-read")), &actual); err != nil || !actual.Coverage.Complete {
						t.Error("negative case lacks real source read", err)
						http.Error(w, "no read", 400)
						return
					}
					readID := actual.Coverage.ReadReceiptID
					if mode == "fabricated read receipt" {
						readID = "never-issued-read-receipt"
					}
					payload["evidence"] = map[string]any{"sourceRefIds": []string{"professional-source"}, "readReceiptIds": []string{readID}}
					if mode == "nested sourceRefId" {
						payload["sourceClaims"].([]any)[0].(map[string]any)["sourceRefId"] = "never-issued-nested-source"
					}
					if mode == "nested sourceRefIds" {
						payload["continuityChecks"].([]any)[0].(map[string]any)["sourceRefIds"] = []string{"never-issued-nested-source"}
					}
					if strings.HasPrefix(mode, "nested sourceRef") {
						if err := drama.ValidatePayload(taskType, []byte(dramaE2ERoleResult(taskType, digest, payload))); err != nil {
							t.Error("nested reference negative case must pass its independent typed schema", err)
							http.Error(w, "invalid typed negative fixture", 400)
							return
						}
					}
					if mode == "final without submission" {
						canvasMockReply(w, n, nil, dramaE2ERoleResult(taskType, digest, payload))
						return
					}
					if mode == "wrong input digest" {
						digest = strings.Repeat("0", 64)
					}
					canvasMockReply(w, n, []gateway.ToolCall{canvasToolReply("professional-submit", "drama_professional_"+role+"_submit", map[string]any{"expectedInputDigest": digest, "payload": payload, "replacesProposalId": nil})}, "")
				case 3:
					canvasObservedTool(t, request.Messages, "professional-submit")
					payload["summary"] = "这份最后回复没有逐项保留已经提交的同版产物。"
					canvasMockReply(w, n, nil, dramaE2ERoleResult(taskType, digest, payload))
				default:
					t.Error("negative protocol case made extra request", n)
					http.Error(w, "extra step", 500)
				}
			}))
			defer provider.Close()
			a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL + "/v1/chat/completions", Model: "professional-local-fixture", APIKey: "loopback-fixture-only", AllowHTTP: true}, Client: provider.Client()}
			_, configuration, err := a.Gateway.MethodConfiguration("text.generate")
			if err != nil {
				t.Fatal(err)
			}
			target := create("真实完整输入，不允许伪造其已读回执或绕过提交。")
			scope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, target)
			prepared, err := a.Repo.PrepareDrama(ctx, scope, dramaE2EPrepare(target, taskType), configuration)
			if err != nil {
				t.Fatal(err)
			}
			admitted := dramaE2EAdmit(t, a, scope, prepared, configuration)
			if _, err = a.Repo.Transition(ctx, admitted.RunID, Running, "isolated professional negative protocol fixture"); err != nil {
				t.Fatal(err)
			}
			steps := 2
			if mode == "final differs from submission" {
				steps = 3
			}
			for step := 1; step <= steps; step++ {
				result, err := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: step})
				wanted := "continue"
				if step == steps && (mode == "final without submission" || mode == "final differs from submission") {
					wanted = "failed"
				}
				if err != nil || result.Outcome != wanted {
					t.Fatal("negative result crossed evidence/submission contract", mode, step, result, err)
				}
			}
			var finalCount, submittedCount, failedToolCount int
			if err = s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM drama_agent_proposals WHERE task_id=$1 AND operation_id='drama.role.result'),(SELECT count(*) FROM drama_agent_proposals WHERE task_id=$1 AND operation_id=$2),(SELECT count(*) FROM drama_agent_tool_calls WHERE task_id=$1 AND status='failed')`, admitted.TaskID, submitOperation).Scan(&finalCount, &submittedCount, &failedToolCount); err != nil {
				t.Fatal(err)
			}
			wantedSubmit := 0
			if mode == "final differs from submission" {
				wantedSubmit = 1
			}
			if finalCount != 0 || submittedCount != wantedSubmit || calls.Load() != int32(steps) || (mode == "fabricated read receipt" || mode == "wrong input digest" || strings.HasPrefix(mode, "nested sourceRef")) && failedToolCount != 1 {
				t.Fatal("invalid professional result became durable success or lost failed receipt", mode, finalCount, submittedCount, failedToolCount, calls.Load())
			}
		})
	}
}
