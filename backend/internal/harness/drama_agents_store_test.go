package harness

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Storage tests use real Production rows and synthetic already-recorded provider
// steps. Full model protocol admission is exercised by the runtime integration.
func dramaStoreFixture(t *testing.T) (*Activities, ProductionPlan, []Run, []DramaTaskBinding) {
	t.Helper()
	a, _, principal, project, create := productionFixture(t)
	ctx := context.Background()
	ids := []string{create("writer base"), create("unaffected base"), create("review base")}
	scope := Scope{WorkspaceID: principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: principal.UserID, ObjectIDs: ids}
	p, e := a.Repo.CreateProduction(ctx, uuid.NewString(), scope, productionSpec(ids...))
	if e != nil {
		t.Fatal(e)
	}
	p.Spec.DomainProfile = &ProductionDomainProfileV1{SchemaVersion: 1, Kind: "drama-agents-v1", InvocationID: p.ID}
	p.DomainProfile = p.Spec.DomainProfile
	tx, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `UPDATE production_plans SET spec=$2 WHERE id=$1`, p.ID, marshal(p.Spec)); e != nil {
		t.Fatal(e)
	}
	limits := map[string]int{"inputTokenLimit": 12000, "outputTokenLimit": 1000, "maxModelSteps": 4, "maxToolCalls": 8, "maxContextBytes": 100000, "maxContextItems": 8, "maxObservationFrames": 0, "maxAudioSeconds": 0, "deadlineMs": 60000, "maxSchemaRepairRounds": 0, "maxSemanticReworkRounds": 1}
	runs := []Run{}
	bindings := []DramaTaskBinding{}
	for i, task := range p.Tasks {
		task.Spec.RoleID = "episode_writer"
		kind := "episode.draft"
		if i == 2 {
			task.Spec.RoleID = "script_reviewer"
			kind = "script.audit"
		}
		task.Spec.Recipe = "provider.text"
		task.Spec.Budget.MaxSteps = 4
		data := json.RawMessage(`{"source":"fixed"}`)
		digest := dramaStoreDigest(data)
		resource := DramaFrozenResource{InputRefID: "source", Kind: "entity", ID: task.Spec.TargetObjectID, Revision: task.Frozen.ObjectRevision, Digest: digest, Data: data}
		slot := map[string]any{"inputRefId": "source", "sourceRef": map[string]any{"kind": resource.Kind, "id": resource.ID, "revision": resource.Revision, "digest": resource.Digest}, "trust": "quoted_source", "purpose": "source_evidence", "required": true, "requestedRange": map[string]any{"itemIds": []string{resource.ID}}}
		prepared := DramaPrepared{RoleID: task.Spec.RoleID, InputDigest: strings.Repeat("a", 64), ConfigurationID: "test-configuration", Resources: []DramaFrozenResource{resource}, InputVector: map[string]any{"slots": []any{slot}}, Request: DramaPrepareRequest{TaskType: kind, Limits: limits}}
		b := dramaBindingFor(p, task, prepared)
		run := dramaChildRun(p, task, b)
		if _, e = tx.Exec(ctx, `UPDATE production_tasks SET spec=$2 WHERE id=$1`, task.ID, marshal(task.Spec)); e != nil {
			t.Fatal(e)
		}
		if _, e = tx.Exec(ctx, `UPDATE runtime_runs SET data=$2 WHERE id=$1`, run.ID, marshal(run)); e != nil {
			t.Fatal(e)
		}
		if e = BindDramaTaskTx(ctx, tx, b); e != nil {
			t.Fatal(e)
		}
		runs = append(runs, run)
		bindings = append(bindings, b)
		p.Tasks[i] = task
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	return a, p, runs, bindings
}
func dramaSeedAttempt(t *testing.T, a *Activities, run Run) {
	t.Helper()
	_, e := a.Repo.Pool.Exec(context.Background(), `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render,result) VALUES($1,$2,1,'response_saved','{}','{}','{}')`, uuid.NewString(), run.ID)
	if e != nil {
		t.Fatal(e)
	}
}

func TestDramaStorePostgresReceiptReplayConcurrencyAndScope(t *testing.T) {
	a, p, runs, _ := dramaStoreFixture(t)
	ctx := context.Background()
	run := runs[0]
	dramaSeedAttempt(t, a, run)
	var calls atomic.Int32
	var wg sync.WaitGroup
	errors := make(chan error, 2)
	results := make(chan string, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			raw, e := a.Repo.ExecuteDramaTool(ctx, run, 1, "same-call", "drama.script.revision.read", json.RawMessage(`{"inputRefId":"source"}`), func(tx pgx.Tx, b DramaTaskBinding) (json.RawMessage, error) {
				calls.Add(1)
				return json.RawMessage(`{"readReceiptId":"one"}`), nil
			})
			errors <- e
			results <- string(raw)
		}()
	}
	wg.Wait()
	close(errors)
	close(results)
	for e := range errors {
		if e != nil {
			t.Fatal(e)
		}
	}
	for raw := range results {
		if raw != `{"readReceiptId": "one"}` && raw != `{"readReceiptId":"one"}` {
			t.Fatal(raw)
		}
	}
	if calls.Load() != 1 {
		t.Fatal("side effect repeated", calls.Load())
	}
	_, e := a.Repo.ExecuteDramaTool(ctx, run, 1, "same-call", "drama.script.revision.read", json.RawMessage(`{"inputRefId":"changed"}`), func(pgx.Tx, DramaTaskBinding) (json.RawMessage, error) {
		t.Fatal("conflicting replay executed")
		return nil, nil
	})
	if e == nil || !strings.Contains(e.Error(), "DRAMA_IDEMPOTENCY_CONFLICT") {
		t.Fatal(e)
	}
	var failedCalls atomic.Int32
	for i := 0; i < 2; i++ {
		_, e = a.Repo.ExecuteDramaTool(ctx, run, 1, "failed-call", "drama.script.revision.read", json.RawMessage(`{"inputRefId":"source"}`), func(tx pgx.Tx, b DramaTaskBinding) (json.RawMessage, error) {
			failedCalls.Add(1)
			if _, err := a.Repo.SaveDramaProposalTx(ctx, tx, b, "failed-proposal", "test-local", json.RawMessage(`{"text":"must roll back"}`)); err != nil {
				return nil, err
			}
			return nil, &RuntimeError{"DRAMA_TEST_LOCAL_REJECT", "local callback refused"}
		})
		if e == nil || !strings.Contains(e.Error(), "DRAMA_TEST_LOCAL_REJECT") {
			t.Fatal("failure receipt lost", e)
		}
	}
	if failedCalls.Load() != 1 {
		t.Fatal("failed callback retried", failedCalls.Load())
	}
	var partial int
	if e = a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM drama_agent_proposals WHERE task_id=$1`, run.ProductionTaskID).Scan(&partial); e != nil || partial != 0 {
		t.Fatal("failed callback left proposal", partial, e)
	}
	forged := run
	forged.Scope.AllowedTools = append(append([]string{}, run.Scope.AllowedTools...), "provider.image")
	if _, e = a.Repo.DramaContext(ctx, forged); e == nil {
		t.Fatal("forged stored whitelist accepted")
	}
	if _, e = a.Repo.Pool.Exec(ctx, `UPDATE production_tasks SET revision=revision+1,state='running' WHERE id=$1`, p.Tasks[0].ID); e != nil {
		t.Fatal(e)
	}
	if _, e = a.Repo.DramaContext(ctx, run); e != nil {
		t.Fatal("state revision invalidated immutable context", e)
	}
	if _, e = a.Repo.Pool.Exec(ctx, `UPDATE production_tasks SET control='pause' WHERE id=$1`, p.Tasks[0].ID); e != nil {
		t.Fatal(e)
	}
	if _, e = a.Repo.DramaContext(ctx, run); e == nil {
		t.Fatal("paused context allowed")
	}
}

func TestDramaStorePostgresHandoffAndLocalRework(t *testing.T) {
	a, p, runs, bindings := dramaStoreFixture(t)
	ctx := context.Background()
	writer := p.Tasks[0]
	review := p.Tasks[2]
	artifact := ProductionArtifact{ID: uuid.NewString(), TaskID: writer.ID, Generation: 1, RunID: writer.RunID, Report: map[string]any{"candidate": "fixed candidate"}, ContractPassed: true, Disposition: "delivered"}
	_, e := a.Repo.Pool.Exec(ctx, `INSERT INTO production_artifacts(id,task_id,generation,run_id,kind,report,contract_passed,source_revision) VALUES($1,$2,1,$3,'drama.role.result',$4,true,1)`, artifact.ID, artifact.TaskID, artifact.RunID, marshal(artifact.Report))
	if e != nil {
		t.Fatal(e)
	}
	bindings[2].Resources = append(bindings[2].Resources, DramaFrozenResource{InputRefID: "candidate", Kind: "production_artifact", ID: artifact.ID, Revision: 1, Digest: DramaArtifactDigest(artifact), Data: marshal(artifact.Report)})
	var manifest map[string]any
	if e = json.Unmarshal(bindings[2].Manifest, &manifest); e != nil {
		t.Fatal(e)
	}
	resource := bindings[2].Resources[len(bindings[2].Resources)-1]
	sourceRef := map[string]any{"kind": resource.Kind, "id": resource.ID, "revision": resource.Revision, "digest": resource.Digest}
	rng := map[string]any{"itemIds": []string{resource.InputRefID}}
	item := map[string]any{"inputRefId": resource.InputRefID, "sourceRef": sourceRef, "trust": "untrusted_reference", "purpose": "candidate_for_review", "required": true, "coverage": map[string]any{"inputRefId": resource.InputRefID, "sourceRef": sourceRef, "requestedRange": rng, "readRanges": []any{}, "complete": false, "nextCursor": nil}, "byteLength": len(resource.Data), "tokenCount": len(resource.Data), "priority": 1}
	manifest["items"] = append(manifest["items"].([]any), item)
	delete(manifest, "digest")
	manifest["digest"] = dramaStoreDigest(manifest)
	bindings[2].Manifest = marshal(manifest)
	// This fixture freezes the resource before dispatch; production admission does
	// this in its initial binding transaction. No production code mutates bindings.
	_, e = a.Repo.Pool.Exec(ctx, `UPDATE drama_agent_task_bindings SET binding=$3 WHERE task_id=$1 AND generation=$2`, review.ID, review.Generation, marshal(bindings[2]))
	if e != nil {
		t.Fatal(e)
	}
	tx, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if e = CheckDramaHandoffsTx(ctx, tx, bindings[2]); e == nil {
		t.Fatal("unaccepted candidate dispatched")
	}
	tx.Rollback(ctx)
	cmd := DramaHandoffCommand{CommandID: uuid.NewString(), Action: "offer", ProducerTaskID: writer.ID, ProducerGeneration: 1, ArtifactID: artifact.ID, RecipientTaskID: review.ID, RecipientGeneration: 1, Purpose: "candidate_for_review", ExpectedPlanRevision: p.Revision, ExpectedRecipientRevision: review.Revision, ExpectedInputDigest: bindings[2].InputDigest}
	wrongPurpose := cmd
	wrongPurpose.CommandID = uuid.NewString()
	wrongPurpose.Purpose = "diagnostic_reference"
	if _, err := a.Repo.DramaHandoff(ctx, p.Scope, wrongPurpose); err == nil {
		t.Fatal("handoff purpose promoted across fixed manifest")
	}
	offer, e := a.Repo.DramaHandoff(ctx, p.Scope, cmd)
	if e != nil {
		t.Fatal(e)
	}
	cmd.OfferID = offer.OfferID
	cmd.CommandID = uuid.NewString()
	cmd.Action = "accept_for_context"
	if _, e = a.Repo.DramaHandoff(ctx, p.Scope, cmd); e == nil {
		t.Fatal("unvalidated accepted")
	}
	cmd.CommandID = uuid.NewString()
	cmd.Action = "validate"
	if _, e = a.Repo.DramaHandoff(ctx, p.Scope, cmd); e != nil {
		t.Fatal(e)
	}
	cmd.CommandID = uuid.NewString()
	cmd.Action = "accept_for_context"
	accepted, e := a.Repo.DramaHandoff(ctx, p.Scope, cmd)
	if e != nil {
		t.Fatal(e)
	}
	again, e := a.Repo.DramaHandoff(ctx, p.Scope, cmd)
	if e != nil || !dramaJSONEqual(marshal(accepted), marshal(again)) {
		t.Fatal("accept replay", e)
	}
	tx, e = a.Repo.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if e = CheckDramaHandoffsTx(ctx, tx, bindings[2]); e != nil {
		t.Fatal(e)
	}
	tx.Rollback(ctx)
	report := json.RawMessage(`{"schemaVersion":1,"taskType":"script.audit","inputDigest":"` + bindings[2].InputDigest + `","payload":{"reviewedRefId":"candidate","coverage":{},"findings":[{"findingId":"issue-1","code":"EPISODE_SCOPE_EXCEEDED","severity":"required","classification":"semantic","anchorIds":["a1"],"evidenceIds":[],"expectedChange":"limit changed blocks","ownerTaskType":"episode.revise","recheckRule":"check only requested range"}],"resolvedFindingIds":[]},"unresolved":[]}`)
	reviewArtifact := uuid.NewString()
	tx, e = a.Repo.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	_, e = tx.Exec(ctx, `INSERT INTO production_artifacts(id,task_id,generation,run_id,kind,report,contract_passed,source_revision) VALUES($1,$2,1,$3,'drama.role.result',$4,true,1)`, reviewArtifact, review.ID, runs[2].ID, report)
	if e != nil {
		t.Fatal(e)
	}
	findings, e := a.Repo.RecordDramaFindingsTx(ctx, tx, bindings[2], reviewArtifact, report)
	if e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	rework, e := a.Repo.PrepareDramaRework(ctx, p.Scope, DramaReworkCommand{CommandID: uuid.NewString(), TargetTaskID: writer.ID, Generation: 1, ExpectedPlanRevision: p.Revision, ExpectedTaskRevision: writer.Revision, InputDigest: bindings[0].InputDigest, FindingIDs: findings, Reason: "repair only requested episode scope"})
	if e != nil {
		t.Fatal(e)
	}
	if rework.TargetTaskType != "episode.revise" || len(rework.InvalidateTaskIDs) != 2 || len(rework.RetainTaskIDs) != 1 || rework.RetainTaskIDs[0] != p.Tasks[1].ID {
		t.Fatalf("bad locality %+v", rework)
	}
	var count int
	if e = a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM production_task_runs WHERE task_id=$1`, writer.ID).Scan(&count); e != nil || count != 1 {
		t.Fatal("prepare created generation", count, e)
	}
}

func TestDramaStorePostgresReworkRequiresSelectedCandidateSubject(t *testing.T) {
	a, p, runs, bindings := dramaStoreFixture(t)
	ctx := context.Background()
	writer, reviewer := p.Tasks[0], p.Tasks[2]
	// These persisted reports are explicit storage-fixture preconditions. No
	// provider executes, and their insertion makes no content-quality claim.
	candidateID := uuid.NewString()
	candidate := json.RawMessage(`{"candidate":"present but not selected for this review"}`)
	if _, err := a.Repo.Pool.Exec(ctx, `INSERT INTO production_artifacts(id,task_id,generation,run_id,kind,report,contract_passed,source_revision) VALUES($1,$2,1,$3,'drama.role.result',$4,true,1)`, candidateID, writer.ID, writer.RunID, candidate); err != nil {
		t.Fatal(err)
	}
	bindings[2].Resources = append(bindings[2].Resources, DramaFrozenResource{InputRefID: "candidate", Kind: "production_artifact", ID: candidateID, Revision: 1, Digest: dramaStoreDigest(candidate), Data: candidate})
	if _, err := a.Repo.Pool.Exec(ctx, `UPDATE drama_agent_task_bindings SET binding=$3 WHERE task_id=$1 AND generation=$2`, reviewer.ID, reviewer.Generation, marshal(bindings[2])); err != nil {
		t.Fatal(err)
	}
	// The original source remains the report's actual subject even though the
	// same binding also holds the writer's candidate.
	report := json.RawMessage(`{"schemaVersion":1,"taskType":"script.audit","inputDigest":"` + bindings[2].InputDigest + `","payload":{"reviewedRefId":"source","coverage":{},"findings":[{"findingId":"source-issue","code":"EPISODE_SCOPE_EXCEEDED","severity":"required","classification":"semantic","anchorIds":["source-anchor"],"evidenceIds":[],"expectedChange":"repair source only","ownerTaskType":"episode.revise","recheckRule":"read the selected source"}],"resolvedFindingIds":[]},"unresolved":[]}`)
	reviewArtifactID := uuid.NewString()
	tx, err := a.Repo.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `INSERT INTO production_artifacts(id,task_id,generation,run_id,kind,report,contract_passed,source_revision) VALUES($1,$2,1,$3,'drama.role.result',$4,true,1)`, reviewArtifactID, reviewer.ID, runs[2].ID, report); err != nil {
		t.Fatal(err)
	}
	findings, err := a.Repo.RecordDramaFindingsTx(ctx, tx, bindings[2], reviewArtifactID, report)
	if err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var beforeRuns int
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs`).Scan(&beforeRuns); err != nil {
		t.Fatal(err)
	}
	_, err = a.Repo.PrepareDramaRework(ctx, p.Scope, DramaReworkCommand{CommandID: uuid.NewString(), TargetTaskID: writer.ID, Generation: writer.Generation, ExpectedPlanRevision: p.Revision, ExpectedTaskRevision: writer.Revision, InputDigest: bindings[0].InputDigest, FindingIDs: findings, Reason: "must not attribute original source findings to the candidate"})
	if err == nil || !strings.Contains(err.Error(), "DRAMA_REWORK_SUBJECT_MISMATCH") {
		t.Fatal("candidate possession substituted for the selected review subject", err)
	}
	var reworks, afterRuns int
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM drama_agent_reworks),(SELECT count(*) FROM runtime_runs)`).Scan(&reworks, &afterRuns); err != nil {
		t.Fatal(err)
	}
	if reworks != 0 || afterRuns != beforeRuns {
		t.Fatalf("rejected unrelated finding created work: reworks=%d runs=%d->%d", reworks, beforeRuns, afterRuns)
	}
}
