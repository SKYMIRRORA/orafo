package harness

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func TestDramaMemoryPurgeRedactsDerivedBodiesKeepsIdentity(t *testing.T) {
	raw := json.RawMessage(`{"taskId":"original","generation":2,"inputDigest":"original-digest","memorySelections":[{"entries":[{"memoryId":"original-memory","revision":1,"valueSHA256":"hash"}]}],"resources":[{"inputRefId":"candidate-source","id":"artifact-original","digest":"digest","data":{"content":"SECRET"}}],"manifest":{"anchors":[{"value":"SECRET"}]},"frozen":{"objectRevision":3,"content":"SECRET","properties":{"body":"SECRET"}}}`)
	out := redactDramaMemoryContainer(raw)
	if strings.Contains(string(out), "SECRET") || !strings.Contains(string(out), "original-memory") || !strings.Contains(string(out), "artifact-original") || !strings.Contains(string(out), `"memoryPayloadDeleted":true`) {
		t.Fatal(string(out))
	}
	for _, deleted := range []bool{false, true} {
		tx := &directorEvidenceTestTx{rows: []pgx.Row{directorEvidenceValues(false, deleted, false, false)}}
		e := CheckDramaMemoryStateTx(context.Background(), tx, "task", 2)
		if deleted && e == nil || !deleted && e != nil {
			t.Fatal("current tombstone was ignored", e)
		}
	}
	tx := &directorEvidenceTestTx{rows: []pgx.Row{directorEvidenceValues(true, false, "original-run")}}
	meta, deleted, e := DramaMemoryTombstoneReportTx(context.Background(), tx, "task", 2)
	if e != nil || !deleted || meta["runId"] != "original-run" || strings.Contains(string(marshal(meta)), "SECRET") {
		t.Fatal(meta, e)
	}
	result := domain.Result{CommandID: domain.ID(), EventID: 5, Changes: []domain.Change{{ResourceType: "entity", After: domain.Row{"content": "SECRET"}}}, Revisions: map[string]int64{"original": 3}}
	projected := marshal(dramaMemoryResultProjection(result, true))
	if strings.Contains(string(projected), "SECRET") || !strings.Contains(string(projected), result.CommandID) || result.Changes[0].After["content"] != "SECRET" {
		t.Fatal("canonical original receipt was mutated or exposed", string(projected))
	}
}

func TestDramaMemoryPurgePGDirectInheritedAndOriginalUnknown(t *testing.T) {
	a, _, p, pr, create := productionFixture(t)
	ctx := context.Background()
	target := create("原目标")
	canonical := create("SECRET_PRODUCTION_LESSON manually saved canonical")
	var originalCanonicalReceipt string
	if e := a.Repo.Pool.QueryRow(ctx, `SELECT jsonb_build_array(payload,result,changes)::text FROM commands WHERE payload->>'id'=$1`, canonical).Scan(&originalCanonicalReceipt); e != nil {
		t.Fatal(e)
	}
	scope := Scope{WorkspaceID: p.WorkspaceID, ProjectID: pr.ID, BranchID: pr.BranchID, ActorID: p.UserID, ObjectIDs: []string{target}}
	memory := memoryTestCreate(t, a.Repo, scope, "tone", "SECRET_PRODUCTION_LESSON", memoryTestContext(pr.BranchID, target))
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := a.Repo.Pool.Exec(ctx, q, args...); e != nil {
			t.Fatal(e)
		}
	}
	coordinator := Run{ID: domain.ID(), SessionID: domain.ID(), Scope: scope, Goal: "coordinate", Modality: "text", Budget: Budget{MaxSteps: 2, MaxOutputTokens: 100, MaxDurationSeconds: 100}}
	if e := a.Repo.Create(ctx, coordinator); e != nil {
		t.Fatal(e)
	}
	plan := domain.ID()
	exec(`INSERT INTO production_plans(id,run_id,workspace_id,project_id,branch_id,actor_id,spec) VALUES($1,$2,$3,$4,$5,$6,'{}')`, plan, coordinator.ID, p.WorkspaceID, pr.ID, pr.BranchID, p.UserID)
	var runs, tasks, artifacts []string
	var sessions []string
	for i := 0; i < 3; i++ {
		run, task, artifact := domain.ID(), domain.ID(), domain.ID()
		runs = append(runs, run)
		session := domain.ID()
		sessions = append(sessions, session)
		tasks = append(tasks, task)
		artifacts = append(artifacts, artifact)
		selectedID := memory.ID
		if i == 2 {
			selectedID = domain.ID()
		}
		selection := []DramaMemorySelection{{SchemaVersion: 1, Pin: MemoryRetrievalPinV1{ID: domain.ID(), Digest: strings.Repeat("a", 64)}, ScopeDigest: strings.Repeat("b", 64), Entries: []DramaMemoryEntryRef{{MemoryID: selectedID, Revision: 1, ValueSHA256: strings.Repeat("c", 64)}}, Inherited: i == 1}}
		body := marshal(map[string]any{"taskId": task, "generation": 1, "inputDigest": strings.Repeat("a", 64), "memorySelections": selection, "resources": []any{map[string]any{"id": "candidate", "data": "SECRET_PRODUCTION_LESSON"}}, "manifest": map[string]any{"body": "SECRET_PRODUCTION_LESSON"}})
		runData := marshal(Run{ID: run, SessionID: session, Scope: scope, Goal: "SECRET_PRODUCTION_LESSON", Mode: "discuss", Modality: "text", ProductionTaskID: task, ProductionGeneration: 1, ProductionDomain: &ProductionDomainRunV1{SchemaVersion: 1, Kind: "drama-agents-v1", InvocationID: plan, OperationID: "original-admission", ItemID: task, Generation: 1, SourceDigest: strings.Repeat("d", 64)}, Prompt: PromptDefinition{ID: "original-prompt", Version: 3, Sections: []Section{{Content: "SECRET_PRODUCTION_LESSON"}}}})
		originalResult := marshal(gateway.Result{Text: "SECRET_PRODUCTION_LESSON", ProviderRequestID: "original-provider", InputTokens: 7, OutputTokens: 3, Outcome: "unknown_outcome", UsageCertainty: "reported"})
		exec(`INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,step,plan_revision,data,result) VALUES($1,$2,$3,$4,$5,'running',1,4,$6,$7)`, run, p.WorkspaceID, pr.ID, p.UserID, session, runData, originalResult)
		exec(`INSERT INTO production_tasks(id,plan_id,local_id,run_id,state,spec,frozen) VALUES($1,$2,$1,$3,'running','{"goal":"original human goal"}','{}')`, task, plan, run)
		exec(`INSERT INTO production_task_runs(task_id,generation,run_id,plan_revision,spec,frozen) VALUES($1,1,$2,1,'{"goal":"original human goal"}','{}')`, task, run)
		exec(`INSERT INTO drama_agent_task_bindings(task_id,generation,role_id,task_type,input_digest,binding) VALUES($1,1,'episode_writer','episode.draft',$2,$3)`, task, strings.Repeat("a", 64), body)
		exec(`INSERT INTO drama_agent_prepares(command_id,actor_id,workspace_id,project_id,branch_id,request_hash,request,snapshot) VALUES($1,$2,$3,$4,$5,$6,'{}',$7)`, domain.ID(), p.UserID, p.WorkspaceID, pr.ID, pr.BranchID, strings.Repeat("a", 64), body)
		render := marshal(map[string]any{"messages": []any{map[string]any{"content": "SECRET_PRODUCTION_LESSON"}}, "memoryIds": []string{selectedID}, "memoryRetrieval": selection[0].Pin, "memoryHistoryRetrievals": []MemoryRetrievalPinV1{}})
		exec(`INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render,result) VALUES($1,$2,1,'unknown_outcome',$3,$4,$5)`, "unknown-"+run, run, []byte(`{"body":"SECRET_PRODUCTION_LESSON"}`), render, originalResult)
		exec(`INSERT INTO runtime_budget(operation_id,run_id,token_limit,status) VALUES($1,$2,100,'reserved')`, "unknown-"+run, run)
		exec(`INSERT INTO production_artifacts(id,task_id,generation,run_id,kind,report,contract_passed,source_revision) VALUES($1,$2,1,$3,'drama.role.result',$4,true,1)`, artifact, task, run, []byte(`{"payload":{"text":"SECRET_PRODUCTION_LESSON"}}`))
		exec(`INSERT INTO drama_agent_proposals(id,task_id,generation,call_id,operation_id,input_digest,payload,payload_digest) VALUES($1,$2,1,'final-result','drama.role.result',$3,$4,$3)`, domain.ID(), task, strings.Repeat("a", 64), []byte(`{"text":"SECRET_PRODUCTION_LESSON"}`))
		command := domain.ID()
		rework := marshal(map[string]any{"targetTaskId": task, "generation": 1, "reason": "SECRET_PRODUCTION_LESSON", "inputDigest": strings.Repeat("a", 64)})
		exec(`INSERT INTO drama_agent_commands(command_id,plan_id,actor_id,method,request_hash,request,receipt) VALUES($1,$2,$3,'rework.prepare',$4,$5,$5)`, command, plan, p.UserID, strings.Repeat("a", 64), rework)
		exec(`INSERT INTO drama_agent_reworks(id,command_id,task_id,generation,input_digest,finding_ids,receipt) VALUES($1,$2,$3,1,$4,'[]',$5)`, domain.ID(), command, task, strings.Repeat("a", 64), rework)
	}
	if e := a.Repo.UpdateMemory(ctx, p.WorkspaceID, pr.ID, p.UserID, memory.ID, 1, "deleted", ""); e != nil {
		t.Fatal(e)
	}
	for i, run := range runs {
		var body, status, budget string
		if e := a.Repo.Pool.QueryRow(ctx, `SELECT jsonb_build_array(b.binding,a.report,r.data,r.result,x.request,x.render,x.result)::text,x.status,z.status FROM drama_agent_task_bindings b JOIN production_artifacts a ON a.task_id=b.task_id JOIN runtime_runs r ON r.id=a.run_id JOIN runtime_attempts x ON x.run_id=r.id JOIN runtime_budget z ON z.operation_id=x.operation_id WHERE r.id=$1`, run).Scan(&body, &status, &budget); e != nil {
			t.Fatal(e)
		}
		if status != "unknown_outcome" || budget != "reserved" {
			t.Fatal("unknown original attempt or budget changed", status, budget)
		}
		if i < 2 && strings.Contains(body, "SECRET_PRODUCTION_LESSON") || i == 2 && !strings.Contains(body, "SECRET_PRODUCTION_LESSON") {
			t.Fatal("direct/inherited purge crossed identity or missed body", i, body)
		}
		if i < 2 && !strings.Contains(body, `"memoryRetrieval"`) {
			t.Fatal("forget erased original actual-use pin metadata", i)
		}
		if i < 2 {
			var rework string
			if e := a.Repo.Pool.QueryRow(ctx, `SELECT jsonb_build_array(r.receipt,c.request,c.receipt)::text FROM drama_agent_reworks r JOIN drama_agent_commands c ON c.command_id=r.command_id WHERE r.task_id=$1 AND r.generation=1`, tasks[i]).Scan(&rework); e != nil || strings.Contains(rework, "SECRET_PRODUCTION_LESSON") || !strings.Contains(rework, tasks[i]) {
				t.Fatal("rework journal retained derived reason or lost identity", rework, e)
			}
			got, e := a.Repo.Get(ctx, run)
			if e != nil || got.ID != run || got.SessionID != sessions[i] || got.ProductionTaskID != tasks[i] || got.ProductionGeneration != 1 || got.ProductionDomain == nil || got.ProductionDomain.InvocationID != plan || got.ProductionDomain.OperationID != "original-admission" || got.ProductionDomain.ItemID != tasks[i] || got.Mode != "discuss" || got.Step != 1 || got.PlanRevision != 4 || got.Prompt.ID != "original-prompt" || got.Prompt.Version != 3 || len(got.Prompt.Sections) != 0 || got.Goal != "" {
				t.Fatal("forget lost original production identity or retained prompt body", got, e)
			}
			if got.Result.ProviderRequestID != "original-provider" || got.Result.InputTokens != 7 || got.Result.OutputTokens != 3 || got.Result.UsageCertainty != "reported" || got.Result.Outcome != "unknown_outcome" || got.Result.Text != "" {
				t.Fatal("forget lost original observed usage metadata", got.Result)
			}
			var originalGoal string
			if e := a.Repo.Pool.QueryRow(ctx, `SELECT spec->>'goal' FROM production_task_runs WHERE task_id=$1 AND generation=1`, tasks[i]).Scan(&originalGoal); e != nil || originalGoal != "original human goal" {
				t.Fatal("forget mutated original human task contract", originalGoal, e)
			}
		}
		var queued bool
		if e := a.Repo.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_payload_purge WHERE run_id=$1)`, run).Scan(&queued); e != nil || queued != (i < 2) {
			t.Fatal("spool purge queue scope", i, queued, e)
		}
	}
	// A late worker may complete the original unknown attempt, but cannot
	// reconstruct an artifact body from its old in-memory report.
	tx, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	report, deleted, e := DramaMemoryTombstoneReportTx(ctx, tx, tasks[0], 1)
	if e != nil || !deleted || report["runId"] != runs[0] {
		t.Fatal(report, e)
	}
	var original string
	if e = a.Repo.Pool.QueryRow(ctx, `SELECT content FROM creative_entities WHERE id=$1`, target).Scan(&original); e != nil || original == "" {
		t.Fatal("canonical source erased", e)
	}
	var afterCanonicalReceipt, afterCanonical string
	if e := a.Repo.Pool.QueryRow(ctx, `SELECT jsonb_build_array(payload,result,changes)::text FROM commands WHERE payload->>'id'=$1`, canonical).Scan(&afterCanonicalReceipt); e != nil || afterCanonicalReceipt != originalCanonicalReceipt {
		t.Fatal("forget mutated original canonical command receipt storage", e)
	}
	if e := a.Repo.Pool.QueryRow(ctx, `SELECT content FROM creative_entities WHERE id=$1`, canonical).Scan(&afterCanonical); e != nil || afterCanonical != "SECRET_PRODUCTION_LESSON manually saved canonical" {
		t.Fatal("forget erased separately accepted canonical content", afterCanonical, e)
	}
}
