package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/drama"
	"orafo/internal/gateway"
)

// Every artifact in this test originates in the ordinary three-attempt
// read/submit/final chain. SQL mutations below are adversarial corruption or
// current-source changes, never fixtures pretending a successful producer Run.
func TestProfessionalHandoffPGTypedProducerReceiverAndOriginalReceipts(t *testing.T) {
	a, s, principal, project, create := productionFixture(t)
	a.DramaDeveloperAuthorize = professionalSyntheticDeveloper(principal)
	ctx := context.Background()
	professionalPublish(t, s, principal, "episode_writer")
	professionalPublish(t, s, principal, "script_reviewer")
	target := create("原稿：岚把未拆的信放在桌上，她看到封口有一道新划痕。两岗位只能提出候选，不改这段原稿。")
	scope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, target)
	fixtures := professionalPayloadFixtures(t)
	var calls atomic.Int32
	var mu sync.Mutex
	stages := map[string]int{}
	payloads := map[string]map[string]any{}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		var request struct {
			Messages []gateway.Message `json:"messages"`
		}
		if r.URL.Path != "/v1/chat/completions" || json.NewDecoder(r.Body).Decode(&request) != nil {
			t.Error("unexpected local request")
			http.Error(w, "bad wire", 400)
			return
		}
		var contract struct{ TaskType, InputDigest string }
		for _, message := range request.Messages {
			if message.Role == "user" {
				var c struct{ TaskType, InputDigest string }
				if json.Unmarshal([]byte(message.Content), &c) == nil && c.TaskType != "" {
					contract = c
				}
			}
		}
		if contract.TaskType != professionalHandoffProducer && contract.TaskType != professionalHandoffRecipient {
			t.Error("unexpected task", contract)
			http.Error(w, "bad task", 400)
			return
		}
		role := strings.TrimPrefix(contract.TaskType, "professional.")
		stages[contract.InputDigest]++
		n := calls.Add(1)
		switch stages[contract.InputDigest] {
		case 1:
			tools := []gateway.ToolCall{canvasToolReply("read-original", "drama_professional_input_read", map[string]any{"inputRefId": "professional-source"})}
			if role == "script_reviewer" {
				if !strings.Contains(string(marshal(request.Messages)), "Read BOTH professional-source and candidate-source") {
					t.Error("mandatory reviewer policy not present")
				}
				tools = append(tools, canvasToolReply("read-candidate", "drama_professional_input_read", map[string]any{"inputRefId": "candidate-source"}))
			}
			canvasMockReply(w, n, tools, "")
		case 2:
			original := canvasObservedTool(t, request.Messages, "read-original")
			var read professionalRead
			if json.Unmarshal(marshal(original), &read) != nil || read.InputRefID != "professional-source" || !read.Coverage.Complete {
				t.Error("missing real original read")
				http.Error(w, "no read", 400)
				return
			}
			refs, receipts := []string{"professional-source"}, []string{read.Coverage.ReadReceiptID}
			if role == "script_reviewer" {
				actual := canvasObservedTool(t, request.Messages, "read-candidate")
				var candidate professionalRead
				var report drama.RoleResult
				if json.Unmarshal(marshal(actual), &candidate) != nil || candidate.InputRefID != "candidate-source" || !candidate.Coverage.Complete || drama.StrictDecode(candidate.Data, &report) != nil || report.TaskType != professionalHandoffProducer {
					t.Error("not the actual complete typed candidate", actual)
					http.Error(w, "bad candidate read", 400)
					return
				}
				refs = append(refs, candidate.InputRefID)
				receipts = append(receipts, candidate.Coverage.ReadReceiptID)
			}
			var payload map[string]any
			_ = json.Unmarshal(marshal(fixtures[role]), &payload)
			if role == "script_reviewer" {
				payload["findings"] = []any{}
				payload["candidateReview"] = map[string]any{"schemaVersion": 1, "reviewerTaskType": professionalReviewerTask, "subjectTaskType": professionalWriterTask, "reviewedRefId": "candidate-source", "resolutions": []any{}}
			}
			payload["evidence"] = map[string]any{"sourceRefIds": refs, "readReceiptIds": receipts}
			if role == "script_reviewer" {
				payload["findings"] = []any{}
				payload["candidateReview"] = map[string]any{"schemaVersion": 1, "reviewerTaskType": professionalReviewerTask, "subjectTaskType": professionalWriterTask, "reviewedRefId": "candidate-source", "resolutions": []any{}}
			}
			payloads[contract.InputDigest] = payload
			canvasMockReply(w, n, []gateway.ToolCall{canvasToolReply("submit-original", "drama_professional_"+role+"_submit", map[string]any{"expectedInputDigest": contract.InputDigest, "payload": payload, "replacesProposalId": nil})}, "")
		case 3:
			submitted := canvasObservedTool(t, request.Messages, "submit-original")
			if submitted["proposalRefId"] == nil || submitted["notApplied"] != true {
				t.Error("not a real typed submission", submitted)
				http.Error(w, "bad submit", 400)
				return
			}
			canvasMockReply(w, n, nil, dramaE2ERoleResult(contract.TaskType, contract.InputDigest, payloads[contract.InputDigest]))
		default:
			t.Error("unexpected extra attempt")
			http.Error(w, "extra attempt", 500)
		}
	}))
	defer provider.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL + "/v1/chat/completions", Model: "MiniMax-M3", APIKey: "loopback-only", AllowHTTP: true}, Client: provider.Client()}
	_, configuration, err := a.Gateway.MethodConfiguration("text.generate")
	if err != nil {
		t.Fatal(err)
	}
	execute := func(admitted DramaAdmissionReceipt) ProductionArtifact {
		t.Helper()
		before := calls.Load()
		tick, err := a.ProductionReconcile(ctx, ProductionTickInput{PlanID: admitted.PlanID})
		if err != nil || len(tick.Dispatch) != 1 || tick.Dispatch[0].RunID != admitted.RunID {
			t.Fatal("dispatch", tick, err)
		}
		if _, err = a.Repo.Transition(ctx, admitted.RunID, Running, "local professional handoff fixture"); err != nil {
			t.Fatal(err)
		}
		for step := 1; step <= 3; step++ {
			result, err := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: step})
			want := "continue"
			if step == 3 {
				want = "completed"
			}
			if err != nil || result.Outcome != want {
				t.Fatalf("step %d: %+v %v", step, result, err)
			}
			a.Repo = NewRepository(a.Repo.Pool)
			if replay, err := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: step}); err != nil || replay.Outcome != want || calls.Load()-before != int32(step) {
				t.Fatal("original step replay sent again", replay, err, calls.Load()-before)
			}
		}
		if _, err = a.Repo.Transition(ctx, admitted.RunID, Succeeded, "complete exact original professional result"); err != nil {
			t.Fatal(err)
		}
		if _, err = a.ProductionFinish(ctx, tick.Dispatch[0]); err != nil {
			t.Fatal(err)
		}
		p, err := a.Repo.Production(ctx, admitted.PlanID)
		if err != nil {
			t.Fatal(err)
		}
		for _, artifact := range p.Artifacts {
			if artifact.TaskID == admitted.TaskID && artifact.Generation == admitted.Generation {
				if !artifact.ContractPassed || artifact.Disposition != "delivered" || artifact.RunID != admitted.RunID {
					t.Fatal("not original delivered artifact", artifact)
				}
				return artifact
			}
		}
		t.Fatal("no original artifact")
		return ProductionArtifact{}
	}
	prepared, err := a.Repo.PrepareDrama(ctx, scope, dramaE2EPrepare(target, professionalHandoffProducer), configuration)
	if err != nil {
		t.Fatal(err)
	}
	writer := dramaE2EAdmit(t, a, scope, prepared, configuration)
	artifact := execute(writer)
	artifactBefore := marshal(artifact.Report)
	plan, err := a.Repo.Production(ctx, writer.PlanID)
	if err != nil {
		t.Fatal(err)
	}
	reviewRequest := func() DramaPrepareRequest {
		in := dramaE2EPrepare(target, professionalHandoffRecipient)
		in.PlanID = plan.ID
		in.ExpectedPlanRevision = plan.Revision
		in.CandidateArtifactID = artifact.ID
		return in
	}
	assertNoPrepare := func(t *testing.T, request DramaPrepareRequest, sc Scope) {
		t.Helper()
		var before, after int
		var beforeRuns, afterRuns int
		if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM drama_agent_prepares`).Scan(&before); err != nil {
			t.Fatal(err)
		}
		if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs`).Scan(&beforeRuns); err != nil {
			t.Fatal(err)
		}
		if _, err := a.Repo.PrepareDrama(ctx, sc, request, configuration); err == nil {
			t.Fatal("invalid handoff prepared")
		}
		if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM drama_agent_prepares`).Scan(&after); err != nil || after != before || calls.Load() != 3 {
			t.Fatal("failed preparation persisted or dispatched", before, after, calls.Load(), err)
		}
		if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs`).Scan(&afterRuns); err != nil || afterRuns != beforeRuns {
			t.Fatal("failed preparation created a Run", beforeRuns, afterRuns, err)
		}
	}
	t.Run("wrong_target", func(t *testing.T) {
		other := create("另一对象，不能把同计划误当同目标")
		in := reviewRequest()
		in.TargetObjectID = other
		sc := scope
		sc.ObjectIDs = []string{other}
		assertNoPrepare(t, in, sc)
	})
	t.Run("wrong_actor", func(t *testing.T) {
		sc := scope
		sc.ActorID = uuid.NewString()
		assertNoPrepare(t, reviewRequest(), sc)
	})
	t.Run("missing_original_artifact", func(t *testing.T) {
		in := reviewRequest()
		in.CandidateArtifactID = uuid.NewString()
		assertNoPrepare(t, in, scope)
	})
	t.Run("native_reviewer_not_a_professional_adapter", func(t *testing.T) { in := reviewRequest(); in.TaskType = "script.audit"; assertNoPrepare(t, in, scope) })
	for _, change := range []struct {
		name, apply, restore string
		args, restoreArgs    []any
	}{
		{"producer_role", `UPDATE drama_agent_task_bindings SET task_type='professional.colorist' WHERE task_id=$1`, `UPDATE drama_agent_task_bindings SET task_type=$2 WHERE task_id=$1`, []any{writer.TaskID}, []any{writer.TaskID, professionalHandoffProducer}},
		{"original_unknown", `UPDATE runtime_runs SET state='waiting_external' WHERE id=$1`, `UPDATE runtime_runs SET state='succeeded' WHERE id=$1`, []any{writer.RunID}, []any{writer.RunID}},
		{"producer_generation", `UPDATE production_tasks SET generation=generation+1 WHERE id=$1`, `UPDATE production_tasks SET generation=generation-1 WHERE id=$1`, []any{writer.TaskID}, []any{writer.TaskID}},
		{"original_run", `UPDATE production_artifacts SET run_id=$2 WHERE id=$1`, `UPDATE production_artifacts SET run_id=$2 WHERE id=$1`, []any{artifact.ID, plan.RunID}, []any{artifact.ID, writer.RunID}},
		{"untyped_report", `UPDATE production_artifacts SET report='{"text":"not a typed RoleResult"}' WHERE id=$1`, `UPDATE production_artifacts SET report=$2 WHERE id=$1`, []any{artifact.ID}, []any{artifact.ID, artifactBefore}},
		{"typed_report_not_original_final", `UPDATE production_artifacts SET report=jsonb_set(report,'{payload,summary}','"伪造但形状合法的报告"') WHERE id=$1`, `UPDATE production_artifacts SET report=$2 WHERE id=$1`, []any{artifact.ID}, []any{artifact.ID, artifactBefore}},
		{"missing_original_submit", `UPDATE drama_agent_proposals SET operation_id='test-withheld-submit' WHERE task_id=$1 AND operation_id='drama.professional.episode_writer.submit'`, `UPDATE drama_agent_proposals SET operation_id='drama.professional.episode_writer.submit' WHERE task_id=$1 AND operation_id='test-withheld-submit'`, []any{writer.TaskID}, []any{writer.TaskID}},
		{"producer_memory_invalidated", `UPDATE drama_agent_task_bindings SET binding=jsonb_set(binding,'{memoryInvalidated}','true') WHERE task_id=$1`, `UPDATE drama_agent_task_bindings SET binding=binding-'memoryInvalidated' WHERE task_id=$1`, []any{writer.TaskID}, []any{writer.TaskID}},
		{"producer_knowledge_withdrawn", `UPDATE drama_agent_task_bindings SET binding=jsonb_set(binding,'{knowledgeInvalidated}','true') WHERE task_id=$1`, `UPDATE drama_agent_task_bindings SET binding=binding-'knowledgeInvalidated' WHERE task_id=$1`, []any{writer.TaskID}, []any{writer.TaskID}},
		{"current_source_changed_without_revision", `UPDATE creative_entities SET content='原稿：已改版而尚未更新对象修订的攻击输入' WHERE id=$1`, `UPDATE creative_entities SET content=$2 WHERE id=$1`, []any{target}, []any{target, "原稿：岚把未拆的信放在桌上，她看到封口有一道新划痕。两岗位只能提出候选，不改这段原稿。"}},
	} {
		t.Run(change.name, func(t *testing.T) {
			if _, err := s.Pool.Exec(ctx, change.apply, change.args...); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if _, err := s.Pool.Exec(ctx, change.restore, change.restoreArgs...); err != nil {
					t.Fatal(err)
				}
			}()
			assertNoPrepare(t, reviewRequest(), scope)
		})
	}
	var originalFinal []byte
	if err = s.Pool.QueryRow(ctx, `SELECT payload FROM drama_agent_proposals WHERE task_id=$1 AND operation_id='drama.role.result'`, writer.TaskID).Scan(&originalFinal); err != nil {
		t.Fatal(err)
	}
	t.Run("no_final_receipt", func(t *testing.T) {
		if _, err := s.Pool.Exec(ctx, `UPDATE drama_agent_proposals SET operation_id='test-withheld-final' WHERE task_id=$1 AND operation_id='drama.role.result'`, writer.TaskID); err != nil {
			t.Fatal(err)
		}
		defer s.Pool.Exec(ctx, `UPDATE drama_agent_proposals SET operation_id='drama.role.result' WHERE task_id=$1 AND operation_id='test-withheld-final'`, writer.TaskID)
		assertNoPrepare(t, reviewRequest(), scope)
	})
	reviewPrepared, err := a.Repo.PrepareDrama(ctx, scope, reviewRequest(), configuration)
	if err != nil {
		t.Fatal(err)
	}
	if len(reviewPrepared.Resources) != 2 || reviewPrepared.Resources[0].InputRefID != "professional-source" || reviewPrepared.Resources[1].InputRefID != "candidate-source" || reviewPrepared.Resources[1].ID != artifact.ID || reviewPrepared.Resources[1].Revision != int64(writer.Generation) || reviewPrepared.Resources[1].Digest != DramaArtifactDigest(artifact) || !dramaJSONEqual(reviewPrepared.Resources[1].Data, originalFinal) {
		t.Fatal("handoff lost exact original identity", reviewPrepared.Resources)
	}
	// Admission must recheck current producer authority, not trust a prepared
	// copy. The failed original admit command creates no replacement task.
	if _, err = s.Pool.Exec(ctx, `UPDATE drama_agent_task_bindings SET binding=jsonb_set(binding,'{knowledgeInvalidated}','true') WHERE task_id=$1`, writer.TaskID); err != nil {
		t.Fatal(err)
	}
	admitRequest := DramaAdmitRequest{CommandID: uuid.NewString(), PrepareCommandID: reviewPrepared.CommandID, ExpectedInputDigest: reviewPrepared.InputDigest, ApproveTextCalls: reviewPrepared.Request.Budget.MaxSteps, ApproveOutputTokensPerCall: reviewPrepared.Request.Budget.MaxOutputTokens}
	if _, err = a.Repo.AdmitDrama(ctx, scope, admitRequest, configuration); err == nil {
		t.Fatal("admit reused now invalid producer")
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE drama_agent_task_bindings SET binding=binding-'knowledgeInvalidated' WHERE task_id=$1`, writer.TaskID); err != nil {
		t.Fatal(err)
	}
	reviewer, err := a.Repo.AdmitDrama(ctx, scope, admitRequest, configuration)
	if err != nil {
		t.Fatal(err)
	}
	if replay, err := a.Repo.AdmitDrama(ctx, scope, admitRequest, configuration); err != nil || replay != reviewer {
		t.Fatal("original admit replay", replay, err)
	}
	if tick, err := a.ProductionReconcile(ctx, ProductionTickInput{PlanID: plan.ID}); err != nil || len(tick.Dispatch) != 0 {
		t.Fatal("unaccepted candidate dispatched", tick, err)
	}
	plan, err = a.Repo.Production(ctx, plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	recipient, err := a.Repo.ProductionTask(ctx, reviewer.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	handoff := DramaHandoffCommand{CommandID: uuid.NewString(), Action: "offer", ProducerTaskID: writer.TaskID, ProducerGeneration: writer.Generation, ArtifactID: artifact.ID, RecipientTaskID: reviewer.TaskID, RecipientGeneration: reviewer.Generation, Purpose: "candidate_for_review", ExpectedPlanRevision: plan.Revision, ExpectedRecipientRevision: recipient.Revision, ExpectedInputDigest: reviewer.InputDigest}
	for _, purpose := range []string{"diagnostic_reference", "adopted_input"} {
		bad := handoff
		bad.CommandID = uuid.NewString()
		bad.Purpose = purpose
		if _, err = a.Repo.DramaHandoff(ctx, scope, bad); err == nil {
			t.Fatal("professional handoff expanded purpose", purpose)
		}
	}
	offer, err := a.Repo.DramaHandoff(ctx, scope, handoff)
	if err != nil {
		t.Fatal(err)
	}
	if replay, err := a.Repo.DramaHandoff(ctx, scope, handoff); err != nil || replay != offer {
		t.Fatal("offer replay changed identity", replay, err)
	}
	bad := handoff
	bad.Purpose = "diagnostic_reference"
	if _, err = a.Repo.DramaHandoff(ctx, scope, bad); err == nil {
		t.Fatal("same command different intent accepted")
	}
	handoff.OfferID = offer.OfferID
	handoff.Action = "accept_for_context"
	handoff.CommandID = uuid.NewString()
	if _, err = a.Repo.DramaHandoff(ctx, scope, handoff); err == nil {
		t.Fatal("accept without validation")
	}
	for _, action := range []string{"validate", "accept_for_context"} {
		handoff.CommandID = uuid.NewString()
		handoff.Action = action
		receipt, err := a.Repo.DramaHandoff(ctx, scope, handoff)
		if err != nil || receipt.ArtifactDigest != DramaArtifactDigest(artifact) || receipt.InputDigest != reviewer.InputDigest {
			t.Fatal("fixed handoff", receipt, err)
		}
	}
	var reads int
	if err = s.Pool.QueryRow(ctx, `SELECT count(*) FROM drama_agent_tool_calls WHERE task_id=$1`, reviewer.TaskID).Scan(&reads); err != nil || reads != 0 {
		t.Fatal("signed handoff manufactured read evidence", reads, err)
	}
	// Settlement/control compare the original entity projection while also
	// rejecting a producer invalidation. They must not hash the candidate into
	// a different native source format.
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	frozen, handled, err := professionalTaskFrozenTx(ctx, tx, plan, recipient)
	if err != nil || !handled || !sameProductionSource(frozen, recipient.Frozen) {
		t.Fatal("professional settlement projection regressed", handled, err)
	}
	_ = tx.Rollback(ctx)
	_ = execute(reviewer)
	if calls.Load() != 6 {
		t.Fatal("expected three original wire attempts per participant", calls.Load())
	}
	var readSources, receipts int
	if err = s.Pool.QueryRow(ctx, `SELECT count(DISTINCT result->>'inputRefId'),count(*) FROM drama_agent_tool_calls WHERE task_id=$1 AND operation_id=$2 AND status='succeeded'`, reviewer.TaskID, drama.ProfessionalReadOperation).Scan(&readSources, &receipts); err != nil || readSources != 2 || receipts != 2 {
		t.Fatal("not two actual source receipts", readSources, receipts, err)
	}
	var legacyFindings, bodyChanges int
	if err = s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM drama_agent_findings),(SELECT count(*) FROM creative_entities WHERE id=$1 AND content NOT LIKE '原稿：%')`, target).Scan(&legacyFindings, &bodyChanges); err != nil || legacyFindings != 0 || bodyChanges != 0 {
		t.Fatal("professional suggestions adopted or resolved native findings", legacyFindings, bodyChanges, err)
	}
	var unchanged []byte
	if err = s.Pool.QueryRow(ctx, `SELECT report FROM production_artifacts WHERE id=$1`, artifact.ID).Scan(&unchanged); err != nil || !dramaJSONEqual(unchanged, artifactBefore) {
		t.Fatal("handoff changed producer artifact", err)
	}
	// An additional explicitly admitted receiver proves the real final send
	// gate: Meter may wait while the producer is invalidated. No new wire is
	// allowed and the same original attempt must finish not_dispatched.
	plan, err = a.Repo.Production(ctx, plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	nextPrepared, err := a.Repo.PrepareDrama(ctx, scope, reviewRequest(), configuration)
	if err != nil {
		t.Fatal(err)
	}
	next := dramaE2EAdmit(t, a, scope, nextPrepared, configuration)
	plan, err = a.Repo.Production(ctx, plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	nextTask, err := a.Repo.ProductionTask(ctx, next.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	command := DramaHandoffCommand{ProducerTaskID: writer.TaskID, ProducerGeneration: writer.Generation, ArtifactID: artifact.ID, RecipientTaskID: next.TaskID, RecipientGeneration: next.Generation, Purpose: "candidate_for_review", ExpectedPlanRevision: plan.Revision, ExpectedRecipientRevision: nextTask.Revision, ExpectedInputDigest: next.InputDigest}
	for _, action := range []string{"offer", "validate", "accept_for_context"} {
		command.Action, command.CommandID = action, uuid.NewString()
		receipt, err := a.Repo.DramaHandoff(ctx, scope, command)
		if err != nil {
			t.Fatal(err)
		}
		command.OfferID = receipt.OfferID
	}
	tick, err := a.ProductionReconcile(ctx, ProductionTickInput{PlanID: plan.ID})
	if err != nil || len(tick.Dispatch) != 1 || tick.Dispatch[0].TaskID != next.TaskID {
		t.Fatal("additional explicit receiver dispatch", tick, err)
	}
	if _, err = a.Repo.Transition(ctx, next.RunID, Running, "local post-Meter handoff fence"); err != nil {
		t.Fatal(err)
	}
	meter := &councilRevokingMeter{revoke: func() {
		if _, err := s.Pool.Exec(ctx, `UPDATE drama_agent_task_bindings SET binding=jsonb_set(binding,'{memoryInvalidated}','true') WHERE task_id=$1`, writer.TaskID); err != nil {
			t.Fatal(err)
		}
	}}
	a.Meter = meter
	result, err := a.ExecuteStep(ctx, StepInput{RunID: next.RunID, Step: 1})
	if err != nil || result.Outcome != "failed" || calls.Load() != 6 || meter.released != 1 || meter.ended != 1 {
		t.Fatal("invalidated producer crossed final provider gate", result, err, calls.Load(), meter)
	}
	attempt, err := a.Repo.Attempt(ctx, next.RunID+"-step-0001")
	if err != nil || attempt.Status != "failed" || attempt.Error == nil || attempt.Error.Certainty != "not_dispatched" || attempt.Error.Code != "DRAMA_CANDIDATE_STALE" {
		t.Fatal("post-Meter denial lost original attempt", attempt, err)
	}
	var budgetState string
	var actualInput, actualOutput int
	if err = s.Pool.QueryRow(ctx, `SELECT status,actual_input_tokens,actual_output_tokens FROM runtime_budget WHERE operation_id=$1`, attempt.OperationID).Scan(&budgetState, &actualInput, &actualOutput); err != nil || budgetState != "settled" || actualInput != 0 || actualOutput != 0 {
		t.Fatal("post-Meter denial did not settle the original zero-use budget", budgetState, actualInput, actualOutput, err)
	}
	// The common settlement/control helper separately rejects the same now
	// invalid producer, rather than accepting its unchanged local entity alone.
	tx, err = s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = professionalTaskFrozenTx(ctx, tx, plan, nextTask); err == nil {
		t.Fatal("settlement ignored invalid producer")
	}
	_ = tx.Rollback(ctx)
}
