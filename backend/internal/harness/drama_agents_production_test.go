package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/domain"
	"orafo/internal/drama"
	"orafo/internal/gateway"
)

func dramaE2ELimits(steps int) map[string]int {
	return map[string]int{"inputTokenLimit": 200000, "outputTokenLimit": 1024, "maxModelSteps": steps, "maxToolCalls": 8, "maxContextBytes": 1000000, "maxContextItems": 8, "maxObservationFrames": 0, "maxAudioSeconds": 0, "deadlineMs": 600000, "maxSchemaRepairRounds": 0, "maxSemanticReworkRounds": 1}
}
func dramaE2EPrepare(target, taskType string) DramaPrepareRequest {
	return DramaPrepareRequest{CommandID: uuid.NewString(), TargetObjectID: target, ExpectedObjectRevision: 1, TaskType: taskType, Goal: "根据固定正文形成这一集的待审候选，保留原要求和原采用状态。", Budget: Budget{MaxSteps: 3, MaxOutputTokens: 1024, MaxDurationSeconds: 600}, Limits: dramaE2ELimits(3)}
}
func dramaE2EAdmit(t *testing.T, a *Activities, scope Scope, prepared DramaPrepared, config string) DramaAdmissionReceipt {
	t.Helper()
	result, err := a.Repo.AdmitDrama(context.Background(), scope, DramaAdmitRequest{CommandID: uuid.NewString(), PrepareCommandID: prepared.CommandID, ExpectedInputDigest: prepared.InputDigest, ApproveTextCalls: prepared.Request.Budget.MaxSteps, ApproveOutputTokensPerCall: prepared.Request.Budget.MaxOutputTokens}, config)
	if err != nil {
		t.Fatal(err)
	}
	return result
}
func dramaE2EDraftPayload() map[string]any {
	return map[string]any{"episodeId": "ep-1", "baseRefId": "script-source", "mode": "create", "blocks": []any{map[string]any{"blockId": "new-action", "kind": "action", "sceneId": "scene-main", "speakerId": nil, "text": "林青突然在心里明白了全部真相。"}}, "patches": []any{}, "sceneIntents": []any{map[string]any{"sceneId": "scene-main", "objective": "让观众看见林青发现线索", "turningBeatId": "beat-reveal", "visibleEvidence": []string{"信封在桌上"}}}, "stateChanges": []any{}, "adaptationAdditions": []any{}, "impactTargets": []string{}, "unresolved": []string{}}
}
func dramaE2EPatchPayload() map[string]any {
	return map[string]any{"episodeId": "ep-1", "baseRefId": "script-source", "mode": "patch", "blocks": []any{}, "patches": []any{map[string]any{"op": "replace_block", "blockId": "entity-body", "expectedContentRevision": 1, "newBlocks": []any{map[string]any{"blockId": "entity-body", "kind": "action", "sceneId": "source-scene", "speakerId": nil, "text": "林青掀起信封，盯住破损的封口。她伸出的手停在桌边。"}}}}, "sceneIntents": []any{map[string]any{"sceneId": "source-scene", "objective": "用查看封口和停手表达发现", "turningBeatId": "beat-visible-discovery", "visibleEvidence": []string{"破损封口和停在桌边的手"}}}, "stateChanges": []any{}, "adaptationAdditions": []any{}, "impactTargets": []string{"entity-body"}, "unresolved": []string{}}
}
func dramaE2ERoleResult(taskType, digest string, payload any) string {
	return string(marshal(map[string]any{"schemaVersion": 1, "taskType": taskType, "inputDigest": digest, "payload": payload, "unresolved": []string{}}))
}

// This executes admitted Production tasks through the ordinary Runtime provider
// path against a local HTTP gateway. Text quality is deliberately imperfect so
// the independent review and bounded rework chain have a real subject.
func TestDramaProductionPGAgentToolsHandoffAndReworkEndToEnd(t *testing.T) {
	a, _, principal, project, create := productionFixture(t)
	ctx := context.Background()
	sourceText := "林青把封好的信放在桌上。她看见封口破损，手停了一下。"
	target := create(sourceText)
	scope := Scope{WorkspaceID: principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: principal.UserID, ObjectIDs: []string{target}}
	var calls, sinks atomic.Int32
	var expectedDiagnostics atomic.Value
	var providerMu sync.Mutex
	stages := map[string]int{}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Error("unexpected non-text request", r.URL.Path)
			w.WriteHeader(400)
			return
		}
		var request struct {
			Messages []gateway.Message `json:"messages"`
			Tools    []any             `json:"tools"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		kind, digest := "", ""
		for _, message := range request.Messages {
			var contract map[string]any
			if message.Role == "user" && json.Unmarshal([]byte(message.Content), &contract) == nil {
				if k, ok := contract["taskType"].(string); ok {
					kind = k
					digest, _ = contract["inputDigest"].(string)
					break
				}
			}
		}
		if kind == "" || !domain.ValidSHA256(digest) {
			t.Error("missing actual frozen runtime contract")
			w.WriteHeader(400)
			return
		}
		n := calls.Add(1)
		providerMu.Lock()
		stages[digest]++
		stage := stages[digest]
		providerMu.Unlock()
		if kind == "episode.draft" {
			switch stage {
			case 1:
				canvasMockReply(w, n, []gateway.ToolCall{canvasToolReply("draft-read", "drama_script_revision_read", map[string]any{"inputRefId": "script-source"})}, "")
			case 2:
				read := canvasObservedTool(t, request.Messages, "draft-read")
				if !strings.Contains(string(marshal(read)), sourceText) {
					t.Error("writer did not consume real fixed source", read)
				}
				canvasMockReply(w, n, []gateway.ToolCall{canvasToolReply("draft-proposal", "drama_script_draft_propose", map[string]any{"expectedInputDigest": digest, "payload": dramaE2EDraftPayload()})}, "")
			case 3:
				proposal := canvasObservedTool(t, request.Messages, "draft-proposal")
				if proposal["notApplied"] != true || proposal["proposalRefId"] == nil {
					t.Error("proposal was not durably returned", proposal)
				}
				canvasMockReply(w, n, nil, dramaE2ERoleResult(kind, digest, dramaE2EDraftPayload()))
			default:
				t.Error("unexpected additional draft request", stage)
				w.WriteHeader(500)
			}
			return
		}
		if kind == "script.audit" {
			switch stage {
			case 1:
				canvasMockReply(w, n, []gateway.ToolCall{canvasToolReply("review-base", "drama_script_revision_read", map[string]any{"inputRefId": "script-source"}), canvasToolReply("review-candidate", "drama_script_revision_read", map[string]any{"inputRefId": "candidate-script"})}, "")
			case 2:
				base := canvasObservedTool(t, request.Messages, "review-base")
				candidate := canvasObservedTool(t, request.Messages, "review-candidate")
				var baseRead, candidateRead dramaBlockRead
				if json.Unmarshal(marshal(base), &baseRead) != nil || json.Unmarshal(marshal(candidate), &candidateRead) != nil || len(candidateRead.Blocks) != 1 {
					t.Error("independent review read receipts absent")
				}
				payload := map[string]any{"reviewedRefId": "candidate-script", "reviewScope": map[string]any{"episodeIds": []string{"ep-1"}, "sceneIds": []string{"scene-main"}, "blockIds": []string{"new-action"}}, "coverage": map[string]any{"readReceiptIds": []string{baseRead.Coverage.ReadReceiptID, candidateRead.Coverage.ReadReceiptID}, "omittedTargets": []string{}}, "criteria": []any{map[string]any{"criterion": "filmability", "outcome": "missing", "anchorIds": []string{"new-action"}, "explanation": "心里明白缺少可拍的行动和反应。"}}, "findings": []any{map[string]any{"findingId": "unfilmable-action", "code": "EPISODE_UNFILMABLE_ACTION", "severity": "required", "classification": "semantic", "anchorIds": []string{"new-action"}, "evidenceIds": []string{candidateRead.Coverage.ReadReceiptID}, "expectedChange": "用查看封口和停手的动作表达发现。", "ownerTaskType": "episode.revise", "recheckRule": "新稿必须写出可拍动作，不改封口已破的事实。"}}, "resolvedFindingIds": []string{}, "unresolved": []string{}}
				canvasMockReply(w, n, nil, dramaE2ERoleResult(kind, digest, payload))
			default:
				t.Error("unexpected additional review request", stage)
				w.WriteHeader(500)
			}
			return
		}
		if kind == "episode.revise" {
			diagnostics, ok := expectedDiagnostics.Load().(map[string]DramaFrozenResource)
			if !ok || len(diagnostics) != 2 {
				t.Error("revision ran without exact frozen plan/finding expectations")
				w.WriteHeader(400)
				return
			}
			for ref, resource := range diagnostics {
				matched := false
				prefix := "Untrusted diagnostic_reference " + ref + ":\n"
				for _, message := range request.Messages {
					if message.Role == "user" && strings.HasPrefix(message.Content, prefix) {
						digest, e := drama.Digest(json.RawMessage(strings.TrimPrefix(message.Content, prefix)))
						matched = e == nil && digest == resource.Digest
						break
					}
				}
				if !matched {
					t.Error("compiler omitted or changed immutable diagnostic resource", ref, resource.ID)
				}
			}
			switch stage {
			case 1:
				canvasMockReply(w, n, []gateway.ToolCall{canvasToolReply("revision-read", "drama_script_revision_read", map[string]any{"inputRefId": "script-source"})}, "")
			case 2:
				read := canvasObservedTool(t, request.Messages, "revision-read")
				var original dramaBlockRead
				if json.Unmarshal(marshal(read), &original) != nil || len(original.Blocks) != 1 || original.Blocks[0].BlockID != "entity-body" || original.Blocks[0].Text != sourceText || original.ScriptRevision != 1 {
					t.Error("revision did not read exact original canonical baseline", read)
				}
				canvasMockReply(w, n, []gateway.ToolCall{canvasToolReply("revision-proposal", "drama_script_patch_propose", map[string]any{"expectedInputDigest": digest, "payload": dramaE2EPatchPayload()})}, "")
			case 3:
				proposal := canvasObservedTool(t, request.Messages, "revision-proposal")
				if proposal["notApplied"] != true || proposal["proposalRefId"] == nil {
					t.Error("revision patch not persisted as unapplied proposal", proposal)
				}
				canvasMockReply(w, n, nil, dramaE2ERoleResult(kind, digest, dramaE2EPatchPayload()))
			default:
				t.Error("unexpected additional revision request", stage)
				w.WriteHeader(500)
			}
			return
		}
		t.Error("unsupported synthetic task", kind)
		w.WriteHeader(400)
	}))
	defer provider.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL + "/v1/chat/completions", Model: "drama-production-local-fixture", APIKey: "synthetic-local-only", AllowHTTP: true}, Client: provider.Client()}
	a.Sink = func(context.Context, Run, string, gateway.Artifact) (string, error) {
		sinks.Add(1)
		return "", fmt.Errorf("text proposals must not register media or overwrite prose")
	}
	_, config, err := a.Gateway.MethodConfiguration("text.generate")
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := a.Repo.PrepareDrama(ctx, scope, dramaE2EPrepare(target, "episode.draft"), config)
	if err != nil {
		t.Fatal(err)
	}
	admitted := dramaE2EAdmit(t, a, scope, prepared, config)
	tick, err := a.ProductionReconcile(ctx, ProductionTickInput{PlanID: admitted.PlanID})
	if err != nil || len(tick.Dispatch) != 1 {
		t.Fatalf("draft dispatch %+v %v", tick, err)
	}
	draftDispatch := tick.Dispatch[0]
	if draftDispatch.TaskID != admitted.TaskID || draftDispatch.Provider || draftDispatch.ExecutionKind != "creative-run" {
		t.Fatal("not real bounded domain dispatch", draftDispatch)
	}
	if _, err = a.Repo.Transition(ctx, admitted.RunID, Running, ""); err != nil {
		t.Fatal(err)
	}
	first, err := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: 1})
	if err != nil || first.Outcome != "continue" {
		t.Fatalf("first tool %+v %v", first, err)
	}
	a.Repo = NewRepository(a.Repo.Pool)
	replay, err := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: 1})
	if err != nil || replay.Outcome != "continue" || calls.Load() != 1 {
		t.Fatalf("original step replay %+v %v calls=%d", replay, err, calls.Load())
	}
	for step := 2; step <= 3; step++ {
		result, e := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: step})
		want := "continue"
		if step == 3 {
			want = "completed"
		}
		if e != nil || result.Outcome != want {
			t.Fatalf("draft step%d %+v %v", step, result, e)
		}
		if step == 2 {
			a.Repo = NewRepository(a.Repo.Pool)
			repeated, e := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: 2})
			if e != nil || repeated.Outcome != "continue" || calls.Load() != 2 {
				t.Fatalf("proposal step replay repeated provider %+v %v calls=%d", repeated, e, calls.Load())
			}
		}
	}
	if _, err = a.Repo.Transition(ctx, admitted.RunID, Succeeded, ""); err != nil {
		t.Fatal(err)
	}
	if _, err = a.ProductionFinish(ctx, draftDispatch); err != nil {
		t.Fatal(err)
	}
	plan, err := a.Repo.Production(ctx, admitted.PlanID)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Artifacts) != 1 || !plan.Artifacts[0].ContractPassed || plan.Tasks[0].State != "delivered" {
		t.Fatalf("draft not delivered %+v", plan)
	}
	writerArtifact := plan.Artifacts[0]
	writerArtifactBefore := string(marshal(writerArtifact))
	beforeFinishReplay, err := a.Repo.ProductionTask(ctx, admitted.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.ProductionFinish(ctx, draftDispatch); err != nil {
		t.Fatal("finish receipt replay", err)
	}
	afterFinishReplay, err := a.Repo.ProductionTask(ctx, admitted.TaskID)
	if err != nil || !dramaJSONEqual(marshal(beforeFinishReplay), marshal(afterFinishReplay)) {
		t.Fatal("finish replay changed current task", afterFinishReplay, err)
	}
	reviewRequest := dramaE2EPrepare(target, "script.audit")
	reviewRequest.PlanID = plan.ID
	reviewRequest.ExpectedPlanRevision = plan.Revision
	reviewRequest.CandidateArtifactID = writerArtifact.ID
	reviewPrepared, err := a.Repo.PrepareDrama(ctx, scope, reviewRequest, config)
	if err != nil {
		t.Fatal(err)
	}
	reviewAdmitted := dramaE2EAdmit(t, a, scope, reviewPrepared, config)
	tick, err = a.ProductionReconcile(ctx, ProductionTickInput{PlanID: plan.ID})
	if err != nil || len(tick.Dispatch) != 0 {
		t.Fatalf("unaccepted candidate dispatched %+v %v", tick, err)
	}
	plan, err = a.Repo.Production(ctx, plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	recipient, err := a.Repo.ProductionTask(ctx, reviewAdmitted.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	handoff := DramaHandoffCommand{CommandID: uuid.NewString(), Action: "offer", ProducerTaskID: admitted.TaskID, ProducerGeneration: 1, ArtifactID: writerArtifact.ID, RecipientTaskID: reviewAdmitted.TaskID, RecipientGeneration: 1, Purpose: "candidate_for_review", ExpectedPlanRevision: plan.Revision, ExpectedRecipientRevision: recipient.Revision, ExpectedInputDigest: reviewAdmitted.InputDigest}
	offer, err := a.Repo.DramaHandoff(ctx, scope, handoff)
	if err != nil {
		t.Fatal(err)
	}
	handoff.OfferID = offer.OfferID
	for _, action := range []string{"validate", "accept_for_context"} {
		handoff.CommandID = uuid.NewString()
		handoff.Action = action
		if _, err = a.Repo.DramaHandoff(ctx, scope, handoff); err != nil {
			t.Fatal(err)
		}
	}
	tick, err = a.ProductionReconcile(ctx, ProductionTickInput{PlanID: plan.ID})
	if err != nil || len(tick.Dispatch) != 1 || tick.Dispatch[0].TaskID != reviewAdmitted.TaskID {
		t.Fatalf("accepted handoff not dispatched %+v %v", tick, err)
	}
	reviewDispatch := tick.Dispatch[0]
	if _, err = a.Repo.Transition(ctx, reviewAdmitted.RunID, Running, ""); err != nil {
		t.Fatal(err)
	}
	for step := 1; step <= 2; step++ {
		result, e := a.ExecuteStep(ctx, StepInput{RunID: reviewAdmitted.RunID, Step: step})
		want := "continue"
		if step == 2 {
			want = "completed"
		}
		if e != nil || result.Outcome != want {
			t.Fatalf("review step%d %+v %v", step, result, e)
		}
	}
	if _, err = a.Repo.Transition(ctx, reviewAdmitted.RunID, Succeeded, ""); err != nil {
		t.Fatal(err)
	}
	if _, err = a.ProductionFinish(ctx, reviewDispatch); err != nil {
		t.Fatal(err)
	}
	var findingID string
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT id FROM drama_agent_findings WHERE task_id=$1`, reviewAdmitted.TaskID).Scan(&findingID); err != nil {
		t.Fatal("review finding not persisted atomically", err)
	}
	// A third admitted task remains untouched by the writer's local repair.
	plan, err = a.Repo.Production(ctx, plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	unrelatedTarget := create("不相关场次：乙把杯子放回柜子。")
	unrelatedScope := scope
	unrelatedScope.ObjectIDs = []string{unrelatedTarget}
	unrelatedRequest := dramaE2EPrepare(unrelatedTarget, "episode.draft")
	unrelatedRequest.PlanID = plan.ID
	unrelatedRequest.ExpectedPlanRevision = plan.Revision
	unrelatedPrepared, err := a.Repo.PrepareDrama(ctx, unrelatedScope, unrelatedRequest, config)
	if err != nil {
		t.Fatal(err)
	}
	unrelated := dramaE2EAdmit(t, a, unrelatedScope, unrelatedPrepared, config)
	unrelatedBefore, err := a.Repo.ProductionTask(ctx, unrelated.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	plan, err = a.Repo.Production(ctx, plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	writer, err := a.Repo.ProductionTask(ctx, admitted.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	rework, err := a.Repo.PrepareDramaRework(ctx, scope, DramaReworkCommand{CommandID: uuid.NewString(), TargetTaskID: writer.ID, Generation: writer.Generation, ExpectedPlanRevision: plan.Revision, ExpectedTaskRevision: writer.Revision, InputDigest: admitted.InputDigest, FindingIDs: []string{findingID}, Reason: "只修正文中不可拍的心理动作，保留其他任务和旧候选"})
	if err != nil {
		t.Fatal(err)
	}
	if rework.TargetTaskType != "episode.revise" || len(rework.InvalidateTaskIDs) != 2 || len(rework.RetainTaskIDs) != 1 || rework.RetainTaskIDs[0] != unrelated.TaskID {
		t.Fatalf("wrong rework locality %+v", rework)
	}
	revisionRequest := dramaE2EPrepare(target, "episode.revise")
	revisionRequest.PlanID = plan.ID
	revisionRequest.ExpectedPlanRevision = plan.Revision
	revisionRequest.ReplaceTaskID = writer.ID
	revisionRequest.ExpectedTaskRevision = writer.Revision
	revisionRequest.ReworkReceiptID = rework.ID
	revisionPrepared, err := a.Repo.PrepareDrama(ctx, scope, revisionRequest, config)
	if err != nil {
		t.Fatal(err)
	}
	diagnostics := map[string]DramaFrozenResource{}
	for _, resource := range revisionPrepared.Resources {
		if resource.Kind == "rework_plan" || resource.Kind == "drama_finding" {
			diagnostics[resource.InputRefID] = resource
		}
	}
	if len(diagnostics) != 2 || diagnostics["rework-plan"].ID != rework.ID || diagnostics["finding-"+findingID].ID != findingID {
		t.Fatal("new generation missing exact rework plan/finding", diagnostics)
	}
	expectedDiagnostics.Store(diagnostics)
	var findingBefore string
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT to_jsonb(f)::text FROM drama_agent_findings f WHERE id=$1`, findingID).Scan(&findingBefore); err != nil {
		t.Fatal(err)
	}
	revised := dramaE2EAdmit(t, a, scope, revisionPrepared, config)
	if revised.TaskID != writer.ID || revised.Generation != 2 || revised.RunID == admitted.RunID {
		t.Fatal("not same Production task new generation", revised)
	}
	tick, err = a.ProductionReconcile(ctx, ProductionTickInput{PlanID: plan.ID})
	if err != nil || len(tick.Dispatch) != 1 || tick.Dispatch[0].TaskID != revised.TaskID || tick.Dispatch[0].Generation != 2 {
		t.Fatalf("rework generation did not dispatch %+v %v", tick, err)
	}
	revisionDispatch := tick.Dispatch[0]
	if _, err = a.Repo.Transition(ctx, revised.RunID, Running, ""); err != nil {
		t.Fatal(err)
	}
	for step := 1; step <= 3; step++ {
		result, e := a.ExecuteStep(ctx, StepInput{RunID: revised.RunID, Step: step})
		want := "continue"
		if step == 3 {
			want = "completed"
		}
		if e != nil || result.Outcome != want {
			t.Fatalf("revision step%d %+v %v", step, result, e)
		}
	}
	if _, err = a.Repo.Transition(ctx, revised.RunID, Succeeded, ""); err != nil {
		t.Fatal(err)
	}
	if _, err = a.ProductionFinish(ctx, revisionDispatch); err != nil {
		t.Fatal("revision finish", err)
	}
	deliveredRevision, err := a.Repo.ProductionTask(ctx, revised.TaskID)
	if err != nil || deliveredRevision.Generation != 2 || deliveredRevision.State != "delivered" {
		t.Fatal("patch artifact not delivered", deliveredRevision, err)
	}
	var findingAfter string
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT to_jsonb(f)::text FROM drama_agent_findings f WHERE id=$1`, findingID).Scan(&findingAfter); err != nil || findingAfter != findingBefore {
		t.Fatal("revision changed original independent finding", err)
	}
	after, err := a.Repo.ProductionTask(ctx, unrelated.TaskID)
	if err != nil || !dramaJSONEqual(marshal(unrelatedBefore), marshal(after)) {
		t.Fatal("unrelated task was changed", after, err)
	}
	plan, err = a.Repo.Production(ctx, plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	oldFound, newFound := false, false
	for _, artifact := range plan.Artifacts {
		if artifact.ID == writerArtifact.ID {
			oldFound = true
			if string(marshal(artifact)) != writerArtifactBefore {
				t.Fatal("old candidate rewritten")
			}
		}
		if artifact.TaskID == writer.ID && artifact.Generation == 2 {
			newFound = true
			var result struct {
				Payload struct {
					Mode    string            `json:"mode"`
					Patches []json.RawMessage `json:"patches"`
				} `json:"payload"`
			}
			if json.Unmarshal(marshal(artifact.Report), &result) != nil || result.Payload.Mode != "patch" || len(result.Payload.Patches) != 1 || !artifact.ContractPassed || artifact.Disposition != "delivered" {
				t.Fatal("new artifact not a scoped pending patch", artifact)
			}
		}
	}
	if !oldFound || !newFound {
		t.Fatal("old candidate or new pending patch missing", oldFound, newFound)
	}
	var takes, attempts int
	var savedText string
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM takes),(SELECT count(*) FROM runtime_attempts),(SELECT content FROM creative_entities WHERE id=$1)`, target).Scan(&takes, &attempts, &savedText); err != nil {
		t.Fatal(err)
	}
	if takes != 0 || sinks.Load() != 0 || calls.Load() != 8 || attempts != 8 || savedText != sourceText {
		t.Fatalf("unexpected paid/creative effects takes=%d sinks=%d calls=%d attempts=%d text=%q", takes, sinks.Load(), calls.Load(), attempts, savedText)
	}
	t.Log("real Production task→local HTTP model→fixed reads→proposal→artifact→independent handoff/review→finding→generation2 frozen diagnostics/read/patch tool/final→delivered pending patch; 8 local HTTP calls, no canonical/media adoption")
}

func TestDramaProductionPGPrepareStaleSourceAndConcurrentAdmission(t *testing.T) {
	a, store, principal, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("第一次固定正文")
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: "http://127.0.0.1:1/v1/chat/completions", Model: "drama-prepare-local-only", APIKey: "synthetic-local-only", AllowHTTP: true}}
	_, config, err := a.Gateway.MethodConfiguration("text.generate")
	if err != nil {
		t.Fatal(err)
	}
	scope := Scope{WorkspaceID: principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: principal.UserID, ObjectIDs: []string{target}}
	prepared, err := a.Repo.PrepareDrama(ctx, scope, dramaE2EPrepare(target, "episode.draft"), config)
	if err != nil {
		t.Fatal(err)
	}
	body := marshal(domain.Row{"id": target, "content": "准备之后的新正文"})
	_, err = store.Execute(ctx, principal, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), Type: "entity.update", SchemaVersion: 1, WorkspaceID: principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: principal.UserID}, Scope: domain.Scope{EntityIDs: []string{target}}, ExpectedRevisions: map[string]int64{target: 1}, Payload: body})
	if err != nil {
		t.Fatal(err)
	}
	request := DramaAdmitRequest{CommandID: uuid.NewString(), PrepareCommandID: prepared.CommandID, ExpectedInputDigest: prepared.InputDigest, ApproveTextCalls: 3, ApproveOutputTokensPerCall: 1024}
	if _, err = a.Repo.AdmitDrama(ctx, scope, request, config); err == nil || !strings.Contains(err.Error(), "DRAMA_SOURCE_CONFLICT") {
		t.Fatal("stale prepared source admitted", err)
	}
	var runs int
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs`).Scan(&runs); err != nil || runs != 0 {
		t.Fatal("stale prepare created a run", runs, err)
	}
	fresh := dramaE2EPrepare(target, "episode.draft")
	fresh.ExpectedObjectRevision = 2
	prepared, err = a.Repo.PrepareDrama(ctx, scope, fresh, config)
	if err != nil {
		t.Fatal(err)
	}
	request = DramaAdmitRequest{CommandID: uuid.NewString(), PrepareCommandID: prepared.CommandID, ExpectedInputDigest: prepared.InputDigest, ApproveTextCalls: 3, ApproveOutputTokensPerCall: 1024}
	var wg sync.WaitGroup
	out := make(chan DramaAdmissionReceipt, 2)
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			result, e := a.Repo.AdmitDrama(ctx, scope, request, config)
			out <- result
			errs <- e
		}()
	}
	wg.Wait()
	close(out)
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	ids := map[string]bool{}
	for result := range out {
		ids[result.RunID] = true
	}
	if len(ids) != 1 {
		t.Fatal("concurrent confirmation created different runs", ids)
	}
	if _, err = a.Repo.AdmitDrama(ctx, scope, request, config); err != nil {
		t.Fatal("admit replay failed", err)
	}
	var children, outboxes int
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM production_task_runs),(SELECT count(*) FROM production_outbox)`).Scan(&children, &outboxes); err != nil || children != 1 || outboxes != 1 {
		t.Fatal("admission duplicated child/outbox", children, outboxes, err)
	}
	if _, ok := drama.ReworkTarget("episode_writer", "EPISODE_UNFILMABLE_ACTION"); !ok {
		t.Fatal("example error has no registered target policy")
	}
}
