package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/drama"
	"orafo/internal/gateway"
)

// This is a real PostgreSQL/loopback protocol test. The hand-written supplier
// responses establish provenance and control flow, not professional quality.
func TestDramaProfessionalReviewPGReadFindingLocalReworkRecheckHandoff(t *testing.T) {
	a, store, principal, project, create := productionFixture(t)
	ctx := context.Background()
	a.DramaDeveloperAuthorize = professionalSyntheticDeveloper(principal)
	professionalPublish(t, store, principal, "episode_writer")
	professionalPublish(t, store, principal, "script_reviewer")
	source := "本轮固定专业文字来源。所有候选仍须人工复核，原正文不得自动改变。"
	target := create(source)
	scope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, target)
	var calls atomic.Int32
	var role string
	var refs []string
	var payload map[string]any
	stage := 0
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Messages []gateway.Message `json:"messages"`
		}
		if r.URL.Path != "/v1/chat/completions" || json.NewDecoder(r.Body).Decode(&request) != nil {
			http.Error(w, "bad loopback request", 400)
			return
		}
		var contract struct{ TaskType, RoleID, InputDigest string }
		for _, message := range request.Messages {
			if message.Role == "user" {
				var candidate struct{ TaskType, RoleID, InputDigest string }
				if json.Unmarshal([]byte(message.Content), &candidate) == nil && candidate.TaskType != "" {
					contract = candidate
				}
			}
		}
		if contract.TaskType != "professional."+role || contract.RoleID != role {
			t.Error("wrong actual professional contract", contract, role)
			http.Error(w, "wrong contract", 400)
			return
		}
		n := calls.Add(1)
		stage++
		if stage <= len(refs) {
			canvasMockReply(w, n, []gateway.ToolCall{canvasToolReply("review-read-"+refs[stage-1], "drama_professional_input_read", map[string]any{"inputRefId": refs[stage-1]})}, "")
			return
		}
		if stage == len(refs)+1 {
			readIDs := []string{}
			for _, ref := range refs {
				observed := canvasObservedTool(t, request.Messages, "review-read-"+ref)
				var actual professionalRead
				if json.Unmarshal(marshal(observed), &actual) != nil || actual.InputRefID != ref || !actual.Coverage.Complete || actual.Coverage.ReadReceiptID == "" {
					t.Error("missing actual fixed read", ref, observed)
					http.Error(w, "missing read", 400)
					return
				}
				if ref == "professional-previous" && !strings.Contains(string(actual.Data), "周询问钥匙来历") {
					t.Error("rework did not actually read its unchanged original candidate")
					http.Error(w, "wrong previous", 400)
					return
				}
				readIDs = append(readIDs, actual.Coverage.ReadReceiptID)
			}
			payload["evidence"] = map[string]any{"sourceRefIds": refs, "readReceiptIds": readIDs}
			if err := drama.ValidatePayload(contract.TaskType, []byte(dramaE2ERoleResult(contract.TaskType, contract.InputDigest, payload))); err != nil {
				t.Error("invalid handwritten protocol payload", err)
				http.Error(w, "bad payload", 400)
				return
			}
			canvasMockReply(w, n, []gateway.ToolCall{canvasToolReply("review-submit", "drama_professional_"+role+"_submit", map[string]any{"expectedInputDigest": contract.InputDigest, "payload": payload, "replacesProposalId": nil})}, "")
			return
		}
		if stage == len(refs)+2 {
			observed := canvasObservedTool(t, request.Messages, "review-submit")
			if observed["notApplied"] != true || observed["inputDigest"] != contract.InputDigest {
				t.Error("final missed actual submission", observed)
				http.Error(w, "missing submit", 400)
				return
			}
			canvasMockReply(w, n, nil, dramaE2ERoleResult(contract.TaskType, contract.InputDigest, payload))
			return
		}
		t.Error("unexpected supplier call", stage)
		http.Error(w, "unexpected additional call", 500)
	}))
	defer provider.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL + "/v1/chat/completions", Model: "professional-review-loopback", APIKey: "loopback-only", AllowHTTP: true}, Client: provider.Client()}
	_, configuration, err := a.Gateway.MethodConfiguration("text.generate")
	if err != nil {
		t.Fatal(err)
	}
	requestFor := func(taskType string, reads int) DramaPrepareRequest {
		request := dramaE2EPrepare(target, taskType)
		request.Budget.MaxSteps, request.Limits = reads+2, dramaE2ELimits(reads+2)
		return request
	}
	admit := func(request DramaPrepareRequest) (DramaPrepared, DramaAdmissionReceipt) {
		t.Helper()
		prepared, err := a.Repo.PrepareDrama(ctx, scope, request, configuration)
		if err != nil {
			t.Fatal(err)
		}
		replay, err := a.Repo.PrepareDrama(ctx, scope, request, configuration)
		if err != nil || !dramaJSONEqual(marshal(prepared), marshal(replay)) {
			t.Fatal("prepare replay changed original identity", err)
		}
		command := DramaAdmitRequest{CommandID: uuid.NewString(), PrepareCommandID: prepared.CommandID, ExpectedInputDigest: prepared.InputDigest, ApproveTextCalls: request.Budget.MaxSteps, ApproveOutputTokensPerCall: request.Budget.MaxOutputTokens}
		admitted, err := a.Repo.AdmitDrama(ctx, scope, command, configuration)
		if err != nil {
			t.Fatal(err)
		}
		recovered, err := a.Repo.AdmitDrama(ctx, scope, command, configuration)
		if err != nil || recovered != admitted {
			t.Fatal("admission replay changed original ID", recovered, admitted, err)
		}
		return prepared, admitted
	}
	run := func(admitted DramaAdmissionReceipt, nextRole string, nextRefs []string, nextPayload map[string]any) ProductionArtifact {
		t.Helper()
		role, refs, payload, stage = nextRole, nextRefs, nextPayload, 0
		before := calls.Load()
		tick, err := a.ProductionReconcile(ctx, ProductionTickInput{PlanID: admitted.PlanID})
		if err != nil {
			t.Fatal(err)
		}
		var dispatch ProductionDispatch
		for _, item := range tick.Dispatch {
			if item.RunID == admitted.RunID {
				dispatch = item
			}
		}
		if dispatch.RunID == "" {
			t.Fatal("missing original dispatch", tick)
		}
		if _, err = a.Repo.Transition(ctx, admitted.RunID, Running, "isolated professional review protocol"); err != nil {
			t.Fatal(err)
		}
		for step := 1; step <= len(refs)+2; step++ {
			out, err := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: step})
			want := "continue"
			if step == len(refs)+2 {
				want = "completed"
			}
			if err != nil || out.Outcome != want {
				t.Fatal("actual professional review step", step, out, err)
			}
			a.Repo = NewRepository(a.Repo.Pool)
			replay, err := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: step})
			if err != nil || replay.Outcome != want || calls.Load()-before != int32(step) {
				t.Fatal("original attempt replay sent again", replay, err, calls.Load()-before)
			}
		}
		if _, err = a.Repo.Transition(ctx, admitted.RunID, Succeeded, "original loopback final completed"); err != nil {
			t.Fatal(err)
		}
		if _, err = a.ProductionFinish(ctx, dispatch); err != nil {
			t.Fatal(err)
		}
		plan, err := a.Repo.Production(ctx, admitted.PlanID)
		if err != nil {
			t.Fatal(err)
		}
		for _, artifact := range plan.Artifacts {
			if artifact.RunID == admitted.RunID {
				if !artifact.ContractPassed || artifact.Disposition != "delivered" {
					t.Fatal("professional artifact not delivered", artifact)
				}
				return artifact
			}
		}
		t.Fatal("original professional artifact missing")
		return ProductionArtifact{}
	}
	handoff := func(producer, recipient DramaAdmissionReceipt, artifact ProductionArtifact) {
		t.Helper()
		plan, err := a.Repo.Production(ctx, recipient.PlanID)
		if err != nil {
			t.Fatal(err)
		}
		task, err := a.Repo.ProductionTask(ctx, recipient.TaskID)
		if err != nil {
			t.Fatal(err)
		}
		command := DramaHandoffCommand{CommandID: uuid.NewString(), Action: "offer", ProducerTaskID: producer.TaskID, ProducerGeneration: producer.Generation, ArtifactID: artifact.ID, RecipientTaskID: recipient.TaskID, RecipientGeneration: recipient.Generation, Purpose: "candidate_for_review", ExpectedPlanRevision: plan.Revision, ExpectedRecipientRevision: task.Revision, ExpectedInputDigest: recipient.InputDigest}
		for _, action := range []string{"offer", "validate", "accept_for_context"} {
			command.CommandID, command.Action = uuid.NewString(), action
			out, err := a.Repo.DramaHandoff(ctx, scope, command)
			if err != nil {
				t.Fatal(action, err)
			}
			recovered, err := a.Repo.DramaHandoff(ctx, scope, command)
			if err != nil || recovered != out {
				t.Fatal("handoff replay changed original receipt", action, recovered, out, err)
			}
			command.OfferID = out.OfferID
			if out.ArtifactDigest != DramaArtifactDigest(artifact) || out.InputDigest != recipient.InputDigest {
				t.Fatal("handoff changed original artifact/digest", out)
			}
		}
	}
	writerPayload := professionalPayloadFixtures(t)["episode_writer"]
	_, writer := admit(requestFor(professionalWriterTask, 1))
	original := run(writer, "episode_writer", []string{"professional-source"}, writerPayload)
	plan, err := a.Repo.Production(ctx, writer.PlanID)
	if err != nil {
		t.Fatal(err)
	}
	reviewRequest := requestFor(professionalReviewerTask, 2)
	reviewRequest.PlanID, reviewRequest.ExpectedPlanRevision, reviewRequest.CandidateArtifactID = plan.ID, plan.Revision, original.ID
	_, reviewer := admit(reviewRequest)
	handoff(writer, reviewer, original)
	reviewPayload := professionalPayloadFixtures(t)["script_reviewer"]
	reviewPayload["candidateReview"] = map[string]any{"schemaVersion": 1, "reviewerTaskType": professionalReviewerTask, "subjectTaskType": professionalWriterTask, "reviewedRefId": "candidate-source", "resolutions": []any{}}
	reviewPayload["limitations"] = []any{}
	paths := []string{"/sceneBeats/0/turn", "/dialogueNotes/0/suggestedLine"}
	issues := []any{}
	for i, path := range paths {
		issues = append(issues, map[string]any{"findingId": []string{"turn-issue", "dialogue-issue"}[i], "code": professionalFindingCode, "path": path, "recheckRule": "实际读取返工后同一字段，并核对与来源一致。", "sourceRefId": "candidate-source", "location": path, "severity": "warning", "issue": "交接动机需要更明确的可见线索", "suggestedRevision": "只调整定位字段，保留其他创作方案"})
	}
	reviewPayload["findings"] = issues
	run(reviewer, "script_reviewer", []string{"professional-source", "candidate-source"}, reviewPayload)
	rows, err := store.Pool.Query(ctx, `SELECT id,finding FROM drama_agent_findings WHERE task_id=$1 ORDER BY local_id`, reviewer.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	ids, findingPaths := []string{}, map[string]string{}
	for rows.Next() {
		var id string
		var raw []byte
		if err = rows.Scan(&id, &raw); err != nil {
			t.Fatal(err)
		}
		var finding dramaStoredFinding
		_ = json.Unmarshal(raw, &finding)
		if finding.OwnerTaskType != professionalWriterTask || len(finding.AnchorIDs) != 1 {
			t.Fatal("wrong professional finding route", finding)
		}
		ids = append(ids, id)
		findingPaths[id] = finding.AnchorIDs[0]
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	if len(ids) != 2 {
		t.Fatal("independent findings not persisted", ids)
	}
	plan, err = a.Repo.Production(ctx, writer.PlanID)
	if err != nil {
		t.Fatal(err)
	}
	writerTask, err := a.Repo.ProductionTask(ctx, writer.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	reworkCommand := DramaReworkCommand{CommandID: uuid.NewString(), TargetTaskID: writer.TaskID, Generation: writer.Generation, ExpectedPlanRevision: plan.Revision, ExpectedTaskRevision: writerTask.Revision, InputDigest: writer.InputDigest, FindingIDs: ids, Reason: "仅修改两个明确定位的专业文字字段"}
	rework, err := a.Repo.PrepareDramaRework(ctx, scope, reworkCommand)
	if err != nil || rework.TargetTaskType != professionalWriterTask {
		t.Fatal("professional rework fell back to legacy episode.revise", rework, err)
	}
	reworkReplay, err := a.Repo.PrepareDramaRework(ctx, scope, reworkCommand)
	if err != nil || !dramaJSONEqual(marshal(reworkReplay), marshal(rework)) {
		t.Fatal("rework replay changed original receipt", err)
	}
	reworkRequest := requestFor(professionalWriterTask, 2)
	reworkRequest.PlanID, reworkRequest.ExpectedPlanRevision, reworkRequest.ReplaceTaskID, reworkRequest.ExpectedTaskRevision, reworkRequest.ReworkReceiptID, reworkRequest.CandidateArtifactID = plan.ID, plan.Revision, writer.TaskID, writerTask.Revision, rework.ID, original.ID
	prepared, revised := admit(reworkRequest)
	if revised.TaskID != writer.TaskID || revised.Generation != 2 {
		t.Fatal("professional rework replaced original task identity", revised)
	}
	for _, resource := range prepared.Resources {
		if resource.ID == original.ID && resource.Kind != "professional_previous" {
			t.Fatal("own previous candidate became dependency", resource)
		}
	}
	currentWriter, err := a.Repo.ProductionTask(ctx, writer.TaskID)
	if err != nil || len(currentWriter.Spec.DependsOn) != 0 {
		t.Fatal("self dependency introduced", currentWriter.Spec.DependsOn, err)
	}
	revisedPayload := professionalPayloadFixtures(t)["episode_writer"]
	revisedPayload["sceneBeats"].([]any)[0].(map[string]any)["turn"] = "周看到钥匙上与门锁相同的刻痕，停手追问来源"
	revisedPayload["dialogueNotes"].([]any)[0].(map[string]any)["suggestedLine"] = "这道刻痕和门锁一样，告诉我是谁交给你的。"
	if !dramaJSONEqual(marshal(writerPayload["episodeObjective"]), marshal(revisedPayload["episodeObjective"])) {
		t.Fatal("unaffected field changed")
	}
	revisedArtifact := run(revised, "episode_writer", []string{"professional-source", "professional-previous"}, revisedPayload)
	plan, err = a.Repo.Production(ctx, writer.PlanID)
	if err != nil {
		t.Fatal(err)
	}
	recheckRequest := requestFor(professionalReviewerTask, 2)
	recheckRequest.PlanID, recheckRequest.ExpectedPlanRevision, recheckRequest.CandidateArtifactID, recheckRequest.RecheckFindingIDs = plan.ID, plan.Revision, revisedArtifact.ID, ids
	bad := recheckRequest
	bad.CommandID = uuid.NewString()
	bad.RecheckFindingIDs = ids[:1]
	if _, err = a.Repo.PrepareDrama(ctx, scope, bad, configuration); err == nil {
		t.Fatal("partial original finding set accepted")
	}
	bad = recheckRequest
	bad.CommandID = uuid.NewString()
	bad.CandidateArtifactID = original.ID
	if _, err = a.Repo.PrepareDrama(ctx, scope, bad, configuration); err == nil {
		t.Fatal("stale original generation accepted as current review")
	}
	bad = recheckRequest
	bad.CommandID = uuid.NewString()
	foreign := scope
	foreign.ActorID = uuid.NewString()
	if _, err = a.Repo.PrepareDrama(ctx, foreign, bad, configuration); err == nil {
		t.Fatal("different actor consumed private review")
	}
	_, rechecker := admit(recheckRequest)
	handoff(revised, rechecker, revisedArtifact)
	recheckPayload := professionalPayloadFixtures(t)["script_reviewer"]
	recheckPayload["limitations"], recheckPayload["findings"] = []any{}, []any{}
	resolutions := []any{}
	for _, id := range ids {
		resolutions = append(resolutions, map[string]any{"findingId": id, "path": findingPaths[id], "outcome": "supported", "evidence": "实际读取当前专业分集候选，该定位字段已补清可见线索与对白。"})
	}
	recheckPayload["candidateReview"] = map[string]any{"schemaVersion": 1, "reviewerTaskType": professionalReviewerTask, "subjectTaskType": professionalWriterTask, "reviewedRefId": "candidate-source", "resolutions": resolutions}
	run(rechecker, "script_reviewer", []string{"professional-source", "candidate-source"}, recheckPayload)
	var closed, findings, attempts int
	var actualSource string
	if err = store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM drama_agent_finding_reviews),(SELECT count(*) FROM drama_agent_findings),(SELECT count(*) FROM runtime_attempts),(SELECT content FROM creative_entities WHERE id=$1)`, target).Scan(&closed, &findings, &attempts, &actualSource); err != nil {
		t.Fatal(err)
	}
	if closed != 2 || findings != 2 || calls.Load() != 15 || attempts != 15 || actualSource != source {
		t.Fatal("professional loop changed canonical/adoption or duplicated attempts", closed, findings, calls.Load(), attempts, actualSource)
	}
	var originalRaw []byte
	if err = store.Pool.QueryRow(ctx, `SELECT report FROM production_artifacts WHERE id=$1`, original.ID).Scan(&originalRaw); err != nil || !dramaJSONEqual(originalRaw, marshal(original.Report)) {
		t.Fatal("original candidate overwritten", err)
	}
	t.Log("professional writer→independent review→2 findings→original writer generation 2 local rework→full independent recheck→2 server closures; 15 loopback attempts; canonical source unchanged")
}
