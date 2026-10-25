package data

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"orafo/internal/domain"
	"orafo/internal/dramacontext"
)

// This is the original data/canonical transaction, not a simulated model wire.
// Both project lineages point to one source; the source body stays on its card.
func TestKnowledgeModelInputPGCrossProjectDirectInheritedAndOriginalReceipts(t *testing.T) {
	f := newDirectorPGFixture(t)
	ctx := context.Background()
	m, grant, _ := grantKnowledgeFixture(t, f.s, f.p)
	ref, e := KnowledgeReferenceForMeme(m, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := f.s.Pool.Exec(ctx, q, args...); e != nil {
			t.Fatal(e)
		}
	}
	second, e := f.s.CreateProject(ctx, f.p, "另一个受影响原工程", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	third, e := f.s.CreateProject(ctx, f.p, "未选此知识的工程", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	marker := "KNOWLEDGE_DERIVED_PRIVATE_MARKER"
	type consumer struct {
		project                        domain.Project
		plan, task, run, artifact, pin string
		inherited                      bool
		ref                            KnowledgeReference
	}
	items := []consumer{{f.project, f.plan, f.task, f.run, f.artifact, domain.ID(), false, ref}, {second, domain.ID(), domain.ID(), domain.ID(), domain.ID(), domain.ID(), true, ref}, {third, domain.ID(), domain.ID(), domain.ID(), domain.ID(), domain.ID(), false, ref}}
	items[2].ref.KnowledgeID = domain.ID()
	for i, c := range items {
		if i > 0 {
			exec(`INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data,result) VALUES($1,$2,$3,$4,$5,'running',$6,'{}')`, c.run, f.p.WorkspaceID, c.project.ID, f.p.UserID, domain.ID(), marshalJSON(domain.Row{"id": c.run, "productionTaskId": c.task, "productionGeneration": 1, "goal": marker, "mode": "discuss", "modality": "text", "productionDomain": domain.Row{"schemaVersion": 1, "kind": "drama-agents-v1", "invocationId": c.plan, "itemId": c.task, "generation": 1}}))
			exec(`INSERT INTO production_plans(id,run_id,workspace_id,project_id,branch_id,actor_id,spec) VALUES($1,$2,$3,$4,$5,$6,'{}')`, c.plan, c.run, f.p.WorkspaceID, c.project.ID, c.project.BranchID, f.p.UserID)
			exec(`INSERT INTO production_tasks(id,plan_id,local_id,run_id,state,spec,frozen) VALUES($1,$2,$1,$3,'running','{}','{}')`, c.task, c.plan, c.run)
			exec(`INSERT INTO production_task_runs(task_id,generation,run_id,plan_revision,spec,frozen) VALUES($1,1,$2,1,'{}','{}')`, c.task, c.run)
			exec(`INSERT INTO drama_agent_task_bindings(task_id,generation,role_id,task_type,input_digest,binding) VALUES($1,1,'episode_writer','episode.draft',$2,'{}')`, c.task, Hash("input"))
			exec(`INSERT INTO production_artifacts(id,task_id,generation,run_id,kind,report,contract_passed,source_revision) VALUES($1,$2,1,$3,'drama.role.result',$4,true,1)`, c.artifact, c.task, c.run, marshalJSON(domain.Row{"text": marker}))
		}
		refs := []KnowledgeReference{c.ref}
		exec(`INSERT INTO drama_knowledge_previews(command_id,workspace_id,actor_id,project_id,branch_id,target_object_id,task_type,request_hash,preview_digest,goal_digest,scope_digest,refs,max_entries,max_characters) VALUES($1,$2,$3,$4,$5,$6,'shot.plan',$7,$7,$7,$7,$8,3,12000)`, c.pin, f.p.WorkspaceID, f.p.UserID, c.project.ID, c.project.BranchID, f.entity, Hash("preview-"+c.pin), marshalJSON(refs))
		selection := []any{domain.Row{"schemaVersion": 1, "pin": domain.Row{"id": c.pin, "digest": Hash("preview-" + c.pin)}, "entries": refs, "inherited": c.inherited}}
		exec(`UPDATE drama_agent_task_bindings SET binding=binding||jsonb_build_object('knowledgeSelections',$2::jsonb) WHERE task_id=$1`, c.task, marshalJSON(selection))
		exec(`INSERT INTO drama_agent_prepares(command_id,workspace_id,project_id,branch_id,actor_id,request_hash,request,snapshot) VALUES($1,$2,$3,$4,$5,$6,'{}',$7)`, domain.ID(), f.p.WorkspaceID, c.project.ID, c.project.BranchID, f.p.UserID, Hash("prepare"), marshalJSON(domain.Row{"taskId": c.task, "knowledgeSelections": selection, "resources": []any{domain.Row{"id": c.artifact, "data": marker}}, "manifest": domain.Row{"text": marker}}))
		if i > 0 {
			render := marshalJSON(domain.Row{"messages": []any{domain.Row{"content": marker}}, "knowledgeIds": []string{c.ref.KnowledgeID}, "knowledgeSelections": selection, "memoryIds": []string{domain.ID()}, "memoryRetrieval": domain.Row{"id": "original-memory-pin", "digest": Hash("memory")}})
			exec(`INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render,result) VALUES($1,$2,1,'unknown_outcome',$3,$4,$5)`, "original-op-"+c.run, c.run, marshalJSON(domain.Row{"text": marker}), render, marshalJSON(domain.Row{"text": marker, "providerRequestId": "provider-original", "inputTokens": 7, "outputTokens": 3, "usageCertainty": "reported", "outcome": "unknown_outcome", "providerJob": domain.Row{"id": "job-original", "kind": "video", "configurationId": domain.ID(), "downloadUrl": "https://invalid/" + marker}}))
			exec(`INSERT INTO runtime_budget(operation_id,run_id,token_limit,status) VALUES($1,$2,100,'reserved')`, "original-op-"+c.run, c.run)
		}
	}
	// Original adopted canonical and receipt must remain byte-identical in storage.
	result, e := f.s.AdoptDramaDirectorCandidate(ctx, f.p, f.project.ID, f.plan, f.artifact, f.request)
	if e != nil {
		t.Fatal(e)
	}
	canonical := func() string {
		t.Helper()
		var body string
		if err := f.s.Pool.QueryRow(ctx, `SELECT jsonb_build_array((SELECT document FROM script_documents WHERE id=$1),(SELECT revision FROM script_documents WHERE id=$1),(SELECT jsonb_agg(to_jsonb(e) ORDER BY id) FROM creative_entities e),(SELECT count(*) FROM drama_director_adoptions),(SELECT count(*) FROM commands),(SELECT count(*) FROM billing_holds))::text`, f.document).Scan(&body); err != nil {
			t.Fatal(err)
		}
		return body
	}
	before := canonical()
	var receiptBefore string
	if e = f.s.Pool.QueryRow(ctx, `SELECT jsonb_build_array(c.payload,c.result,c.changes)::text FROM commands c WHERE id=$1`, result.CommandID).Scan(&receiptBefore); e != nil {
		t.Fatal(e)
	}
	withdraw := KnowledgeModelInputCommand{CommandID: domain.ID(), Action: "withdraw", ExpectedRevision: grant.SourceRevision, ExpectedPermissionRevision: grant.PermissionRevision}
	if _, e = f.s.KnowledgeModelInputCommand(ctx, f.p, m.ID, withdraw); e != nil {
		t.Fatal(e)
	}
	if canonical() != before {
		t.Fatal("withdraw changed adopted canonical state")
	}
	var after string
	if e = f.s.Pool.QueryRow(ctx, `SELECT jsonb_build_array(c.payload,c.result,c.changes)::text FROM commands c WHERE id=$1`, result.CommandID).Scan(&after); e != nil || after != receiptBefore {
		t.Fatal("original receipt storage changed", e)
	}
	for i, c := range items {
		var invalid, deleted bool
		var body string
		if e = f.s.Pool.QueryRow(ctx, `SELECT COALESCE((binding->>'knowledgeInvalidated')::boolean,false),COALESCE((binding->>'knowledgePayloadDeleted')::boolean,false),binding::text FROM drama_agent_task_bindings WHERE task_id=$1`, c.task).Scan(&invalid, &deleted, &body); e != nil {
			t.Fatal(e)
		}
		if invalid != (i < 2) || deleted != (i < 2) {
			t.Fatal("workspace lineage match wrong", i, invalid, deleted, body)
		}
		if i == 1 {
			var status, budget string
			if e = f.s.Pool.QueryRow(ctx, `SELECT jsonb_build_array(a.request,a.render,a.result,r.data)::text,a.status,z.status FROM runtime_attempts a JOIN runtime_runs r ON r.id=a.run_id JOIN runtime_budget z ON z.operation_id=a.operation_id WHERE a.run_id=$1`, c.run).Scan(&body, &status, &budget); e != nil {
				t.Fatal(e)
			}
			for _, required := range []string{"provider-original", "job-original", "original-memory-pin", c.ref.KnowledgeID, c.pin, `"inputTokens": 7`} {
				if !strings.Contains(body, required) {
					t.Fatal("actual-use identity/usage lost", required, body)
				}
			}
			if strings.Contains(body, marker) || strings.Contains(body, "downloadUrl") || status != "unknown_outcome" || budget != "reserved" {
				t.Fatal("body revived, unknown or accounting changed", body, status, budget)
			}
		}
		var pd, iv bool
		if e = f.s.Pool.QueryRow(ctx, `SELECT payload_deleted,invalidated FROM drama_knowledge_previews WHERE command_id=$1`, c.pin).Scan(&pd, &iv); e != nil || pd != (i < 2) || iv != (i < 2) {
			t.Fatal("preview metadata scope", pd, iv, e)
		}
	}
	history, e := f.s.ReadDramaDirectorCandidate(ctx, f.p, f.project.ID, f.plan, f.artifact)
	if e != nil || !history.KnowledgePayloadDeleted || history.MemoryPayloadDeleted || history.Adoption == nil || len(history.Adoption.Result.Changes) != 0 || len(history.Shots) != 0 {
		t.Fatal("forgotten history leaked or lost typed metadata", history, e)
	}
	r, e := f.s.ReadDramaDirectorAdoption(ctx, f.p, f.project.ID, f.plan, f.artifact, result.CommandID)
	if e != nil || len(r.Changes) != 0 || r.CommandID != result.CommandID {
		t.Fatal("original receipt projection", r, e)
	}
	m, e = f.s.KnowledgeMeme(ctx, f.p, m.ID)
	if e != nil || m.Summary == "" || m.ModelInputPermission.Status != "revoked" {
		t.Fatal("source card removed", m, e)
	}
}

// Deterministic row-lock barrier: withdrawal must wait for the same original Run
// that Settle owns. A result written before releasing that lock is then erased.
func TestKnowledgeModelInputPGWaitsOriginalRunThenPurgesLateResult(t *testing.T) {
	f := newDirectorPGFixture(t)
	ctx := context.Background()
	m, grant, _ := grantKnowledgeFixture(t, f.s, f.p)
	ref, _ := KnowledgeReferenceForMeme(m, time.Now())
	selection := []any{domain.Row{"schemaVersion": 1, "pin": domain.Row{"id": domain.ID(), "digest": Hash("pin")}, "entries": []KnowledgeReference{ref}}}
	if _, e := f.s.Pool.Exec(ctx, `UPDATE drama_agent_task_bindings SET binding=binding||jsonb_build_object('knowledgeSelections',$2::jsonb) WHERE task_id=$1`, f.task, marshalJSON(selection)); e != nil {
		t.Fatal(e)
	}
	holder, e := f.s.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer holder.Rollback(ctx)
	var pid int
	var locked string
	if e = holder.QueryRow(ctx, `SELECT pg_backend_pid(),id FROM runtime_runs WHERE id=$1 FOR UPDATE`, f.run).Scan(&pid, &locked); e != nil {
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() {
		_, e := f.s.KnowledgeModelInputCommand(ctx, f.p, m.ID, KnowledgeModelInputCommand{CommandID: domain.ID(), Action: "withdraw", ExpectedRevision: grant.SourceRevision, ExpectedPermissionRevision: grant.PermissionRevision})
		done <- e
	}()
	deadline := time.NewTimer(8 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	blocked := false
	for !blocked {
		select {
		case e := <-done:
			t.Fatal("withdraw passed held Run lock", e)
		case <-deadline.C:
			t.Fatal("no observable original Run lock wait")
		case <-tick.C:
			e = f.s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE wait_event_type='Lock' AND $1=ANY(pg_blocking_pids(pid)) AND query LIKE '%SELECT r.id FROM runtime_runs r%')`, pid).Scan(&blocked)
			if e != nil {
				t.Fatal(e)
			}
		}
	}
	if _, e = holder.Exec(ctx, `UPDATE runtime_attempts SET result=$2 WHERE run_id=$1`, f.run, marshalJSON(domain.Row{"text": "LATE_PRIVATE_PROVIDER_RESULT", "providerRequestId": "original-operation", "inputTokens": 4, "usageCertainty": "reported"})); e != nil {
		t.Fatal(e)
	}
	if e = holder.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	if e = <-done; e != nil {
		t.Fatal(e)
	}
	var body string
	if e = f.s.Pool.QueryRow(ctx, `SELECT result::text FROM runtime_attempts WHERE run_id=$1`, f.run).Scan(&body); e != nil || strings.Contains(body, "LATE_PRIVATE") || !strings.Contains(body, "original-operation") {
		t.Fatal("late result retained body or lost receipt", body, e)
	}
	// The durable marker is the original Settle guard, not permission to resend.
	var count int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_payload_purge WHERE run_id=$1`, f.run).Scan(&count); e != nil || count != 1 {
		t.Fatal(count, e)
	}
}

func TestKnowledgeModelInputPGExpiredPermissionBlocksReadOnlyAdoptability(t *testing.T) {
	f := newDirectorPGFixture(t)
	ctx := context.Background()
	m, _, _ := grantKnowledgeFixture(t, f.s, f.p)
	past := time.Now().UTC().Add(-time.Second)
	m.ModelInputPermission.ValidUntil = &past
	// Fix the same original metadata to an already elapsed validity interval;
	// no invalidated flag is set, so this isolates the current-time gate.
	ref := KnowledgeReference{KnowledgeID: m.ID, Revision: m.Revision, DocumentDigest: KnowledgeMemeDocumentDigest(m), PermissionRevision: m.ModelInputPermission.Revision, PermissionDigest: KnowledgePermissionDigest(m.ModelInputPermission)}
	pin, digest := domain.ID(), Hash("expired exact fixed preview")
	if _, e := f.s.Pool.Exec(ctx, `UPDATE knowledge_memes SET document=$3 WHERE workspace_id=$1 AND id=$2`, f.p.WorkspaceID, m.ID, marshalJSON(m)); e != nil {
		t.Fatal(e)
	}
	if _, e := f.s.Pool.Exec(ctx, `INSERT INTO drama_knowledge_previews(command_id,workspace_id,actor_id,project_id,branch_id,target_object_id,task_type,request_hash,preview_digest,goal_digest,scope_digest,refs,max_entries,max_characters) VALUES($1,$2,$3,$4,$5,$6,'shot.plan',$7,$7,$7,$7,$8,3,12000)`, pin, f.p.WorkspaceID, f.p.UserID, f.project.ID, f.project.BranchID, f.entity, digest, marshalJSON([]KnowledgeReference{ref})); e != nil {
		t.Fatal(e)
	}
	selection := []any{domain.Row{"schemaVersion": 1, "pin": domain.Row{"id": pin, "digest": digest}, "entries": []KnowledgeReference{ref}, "inherited": false}}
	if _, e := f.s.Pool.Exec(ctx, `UPDATE drama_agent_task_bindings SET binding=binding||jsonb_build_object('knowledgeSelections',$2::jsonb) WHERE task_id=$1`, f.task, marshalJSON(selection)); e != nil {
		t.Fatal(e)
	}
	before := f.state(t)
	view, e := f.s.ReadDramaDirectorCandidate(ctx, f.p, f.project.ID, f.plan, f.artifact)
	if e != nil || view.Adoptable || view.KnowledgePayloadDeleted || view.KnowledgeInvalidated || len(view.Payload.Shots) == 0 || len(view.Blockers) == 0 {
		t.Fatal("expiry was adopted, purged, or not readable historically", view, e)
	}
	if after := f.state(t); after != before {
		t.Fatal("read-only expiry affordance wrote state")
	}
}

func TestKnowledgeModelInputPGMixedContextPurgeKeepsBothRunFlags(t *testing.T) {
	for _, knowledgeFirst := range []bool{false, true} {
		t.Run(map[bool]string{true: "knowledge_then_memory", false: "memory_then_knowledge"}[knowledgeFirst], func(t *testing.T) {
			f := newDirectorPGFixture(t)
			ctx := context.Background()
			m, receipt, _ := grantKnowledgeFixture(t, f.s, f.p)
			ref, _ := KnowledgeReferenceForMeme(m, time.Now())
			memory := domain.ID()
			knowledge := []any{domain.Row{"schemaVersion": 1, "pin": domain.Row{"id": domain.ID(), "digest": Hash("original pin")}, "entries": []KnowledgeReference{ref}, "inherited": false}}
			memories := []any{domain.Row{"schemaVersion": 1, "pin": domain.Row{"id": domain.ID(), "digest": Hash("original memory")}, "entries": []any{domain.Row{"memoryId": memory, "revision": 1, "valueSHA256": Hash("memory")}}}}
			if _, e := f.s.Pool.Exec(ctx, `UPDATE drama_agent_task_bindings SET binding=binding||jsonb_build_object('knowledgeSelections',$2::jsonb,'memorySelections',$3::jsonb) WHERE task_id=$1`, f.task, marshalJSON(knowledge), marshalJSON(memories)); e != nil {
				t.Fatal(e)
			}
			forgetMemory := func() {
				t.Helper()
				tx, e := f.s.Pool.Begin(ctx)
				if e != nil {
					t.Fatal(e)
				}
				defer tx.Rollback(ctx)
				var run string
				if e = tx.QueryRow(ctx, `SELECT id FROM runtime_runs WHERE id=$1 FOR UPDATE`, f.run).Scan(&run); e != nil {
					t.Fatal(e)
				}
				if e = dramacontext.InvalidateMemoryProjectTx(ctx, tx, f.p.WorkspaceID, f.project.ID, memory, true); e != nil {
					t.Fatal(e)
				}
				if e = tx.Commit(ctx); e != nil {
					t.Fatal(e)
				}
			}
			withdraw := func() {
				t.Helper()
				if _, e := f.s.KnowledgeModelInputCommand(ctx, f.p, m.ID, KnowledgeModelInputCommand{CommandID: domain.ID(), Action: "withdraw", ExpectedRevision: receipt.SourceRevision, ExpectedPermissionRevision: receipt.PermissionRevision}); e != nil {
					t.Fatal(e)
				}
			}
			if knowledgeFirst {
				withdraw()
				forgetMemory()
			} else {
				forgetMemory()
				withdraw()
			}
			var raw string
			if e := f.s.Pool.QueryRow(ctx, `SELECT jsonb_build_array(r.data,b.binding,g.frozen)::text FROM runtime_runs r JOIN production_task_runs g ON g.run_id=r.id JOIN drama_agent_task_bindings b ON b.task_id=g.task_id AND b.generation=g.generation WHERE r.id=$1`, f.run).Scan(&raw); e != nil {
				t.Fatal(e)
			}
			var values []map[string]any
			if json.Unmarshal([]byte(raw), &values) != nil {
				t.Fatal(raw)
			}
			for i, v := range values {
				if v["memoryPayloadDeleted"] != true || v["knowledgePayloadDeleted"] != true {
					t.Fatal("mixed source purge lost prior durable fact", i, raw)
				}
			}
		})
	}
}
