package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"orafo/internal/gateway"
)

func cancelledPlaceholderFixture(t *testing.T) (*promptFixture, ProductionPlan, ProductionTask, SkillInvocationInputV1) {
	t.Helper()
	ctx := context.Background()
	f, _, in := invocationPGFixture(t)
	preview, e := f.a.Repo.PreviewSkillInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.CreateSkillInvocation(ctx, f.scope, CreateSkillInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}, f.a.Gateway); e != nil {
		t.Fatal(e)
	}
	p, e := f.a.Repo.Production(ctx, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	var target ProductionTask
	for _, v := range p.Tasks {
		if v.Spec.LocalID == "picture" {
			target = v
		}
	}
	c := SkillInvocationInputV1{SchemaVersion: 1, MessageID: uuid.NewString(), InvocationID: p.ID, Kind: "cancel", StageID: target.Spec.LocalID, TaskID: target.ID, Generation: target.Generation, RunID: target.RunID, ExpectedPlanRevision: p.Revision, ExpectedTaskRevision: target.Revision, Text: "结束未派发的后续阶段"}
	if _, e = f.a.Repo.AcceptSkillInvocationInput(ctx, f.scope, c); e != nil {
		t.Fatal(e)
	}
	return f, p, target, c
}

func TestProductionCancelledPlaceholderPGNegativeGuards(t *testing.T) {
	f, p, target, _ := cancelledPlaceholderFixture(t)
	ctx := context.Background()
	// Reproduce an old applied receipt without invoking the new settlement.
	tx, e := f.s.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	p, e = lockProduction(ctx, tx, p.ID)
	if e == nil {
		e = f.a.Repo.applyProductionInputs(ctx, tx, &p)
	}
	if e != nil {
		tx.Rollback(ctx)
		t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	target, e = f.a.Repo.ProductionTask(ctx, target.ID)
	if e != nil {
		t.Fatal(e)
	}
	tests := []struct {
		name, sql string
		active    bool
	}{
		{"active-workflow", "", true},
		{"dispatching-attempt", `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render) VALUES('guard',$1,1,'dispatching','{}','{}')`, false},
		{"unknown-attempt", `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render) VALUES('guard',$1,1,'unknown_outcome','{}','{}')`, false},
		{"accepted-pending", `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render) VALUES('guard',$1,1,'accepted_pending','{}','{}')`, false},
		{"even-failed-attempt", `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render) VALUES('guard',$1,1,'failed','{}','{}')`, false},
		{"checkpoint", `INSERT INTO runtime_checkpoints(run_id,step,snapshot) VALUES($1,0,'{}')`, false},
		{"budget-without-this-run-attempt", `WITH prior AS (INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render) SELECT 'other-budget',p.run_id,1,'failed','{}','{}' FROM production_plans p JOIN production_tasks t ON t.plan_id=p.id WHERE t.run_id=$1 RETURNING operation_id) INSERT INTO runtime_budget(operation_id,run_id,token_limit,status) SELECT operation_id,$1,1,'released' FROM prior`, false},
		{"artifact", `INSERT INTO production_artifacts(id,task_id,generation,run_id,kind,contract_passed,source_revision) SELECT 'guard',id,generation,run_id,'provider.image',false,1 FROM production_tasks WHERE run_id=$1`, false},
		{"runtime-start", `INSERT INTO runtime_outbox(run_id,kind) VALUES($1,'start')`, false},
		{"delivered-runtime-start", `INSERT INTO runtime_outbox(run_id,kind,delivered_at) VALUES($1,'start',now())`, false},
		{"production-child-start", `INSERT INTO production_outbox(plan_id,workflow_id,kind) SELECT plan_id,'orafo-production-task-'||run_id,'start' FROM production_tasks WHERE run_id=$1`, false},
		{"step-advanced", `UPDATE runtime_runs SET step=1 WHERE id=$1`, false},
		{"wrong-run-control", `UPDATE runtime_runs SET control='pause' WHERE id=$1`, false},
		{"running-not-placeholder", `UPDATE runtime_runs SET state='running' WHERE id=$1`, false},
		{"old-generation", `UPDATE production_tasks SET generation=generation+1 WHERE run_id=$1`, false},
		{"wrong-branch", `UPDATE runtime_runs SET data=jsonb_set(data,'{scope,branchId}','"wrong-branch"') WHERE id=$1`, false},
		{"wrong-scope-columns", `UPDATE runtime_runs SET workspace_id='wrong-workspace' WHERE id=$1`, false},
		{"wrong-target", `UPDATE runtime_runs SET data=jsonb_set(data,'{scope,objectIds}','["wrong-object"]') WHERE id=$1`, false},
		{"old-plan-binding", `UPDATE production_task_runs SET plan_revision=plan_revision+1 WHERE run_id=$1`, false},
		{"unapplied-cancel", `UPDATE production_inputs SET receipt='received' WHERE plan_id=(SELECT plan_id FROM production_tasks WHERE run_id=$1)`, false},
		{"wrong-receipt-generation", `UPDATE production_inputs SET result='{}' WHERE plan_id=(SELECT plan_id FROM production_tasks WHERE run_id=$1)`, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tx, e := f.s.Pool.Begin(ctx)
			if e != nil {
				t.Fatal(e)
			}
			defer tx.Rollback(ctx)
			locked, e := lockProduction(ctx, tx, p.ID)
			if e != nil {
				t.Fatal(e)
			}
			if test.sql != "" {
				if _, e = tx.Exec(ctx, test.sql, target.RunID); e != nil {
					t.Fatal(e)
				}
			}
			before, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, target.RunID))
			if e != nil {
				t.Fatal(e)
			}
			if e = settleCancelledProductionPlaceholder(ctx, tx, locked, target, test.active); e != nil {
				t.Fatal(e)
			}
			after, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, target.RunID))
			if e != nil || string(marshal(before)) != string(marshal(after)) {
				t.Fatal("guard changed original Run", e)
			}
			var count int
			if e = tx.QueryRow(ctx, `SELECT count(*) FROM runtime_events WHERE run_id=$1 AND event_type='production.cancel_placeholder_settled'`, target.RunID).Scan(&count); e != nil || count != 0 {
				t.Fatal(count, e)
			}
		})
	}
	if _, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: p.ID}); e != nil {
		t.Fatal(e)
	}
	run, e := f.a.Repo.Get(ctx, target.RunID)
	if e != nil || run.State != Cancelled {
		t.Fatal("original orphan not repaired after guard transactions rolled back", run.State, e)
	}
}

func TestProductionCancelledPlaceholderPGCancelLocksBeforeLatePrepare(t *testing.T) {
	f, p, target, _ := cancelledPlaceholderFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tx, e := f.s.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	p, e = lockProduction(ctx, tx, p.ID)
	if e != nil {
		t.Fatal(e)
	}
	if e = f.a.Repo.applyProductionInputs(ctx, tx, &p); e != nil {
		t.Fatal(e)
	}
	target, e = scanProductionTask(tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE id=$1`, target.ID))
	if e != nil {
		t.Fatal(e)
	}
	if e = settleCancelledProductionPlaceholder(ctx, tx, p, target, false); e != nil {
		t.Fatal(e)
	}
	stale, e := f.a.Repo.Get(ctx, target.RunID)
	if e != nil {
		t.Fatal(e)
	}
	stale.State = Running
	stale.Control = ""
	var blockerPID int
	if e = tx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&blockerPID); e != nil {
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() {
		owned, err := f.a.Repo.PrepareAttempt(ctx, stale, Attempt{RunID: stale.ID, OperationID: stale.ID + "-step-0001", Step: 1, Request: gateway.Request{Modality: "image", Count: 1, MaxOutputTokens: 1}})
		if owned {
			err = fmt.Errorf("late worker acquired attempt")
		}
		done <- err
	}()
	// Observe an actual PostgreSQL lock wait, rather than guessing a goroutine
	// schedule. This invocation waits on the Production lock before the Run.
	for {
		var blocked bool
		e = f.s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE wait_event_type='Lock' AND $1=ANY(pg_blocking_pids(pid)))`, blockerPID).Scan(&blocked)
		if e != nil {
			t.Fatal(e)
		}
		if blocked {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("Prepare passed cancel lock: %v", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(5 * time.Millisecond):
		}
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	if err := <-done; err == nil || !strings.Contains(err.Error(), "CONTROL_PENDING") {
		t.Fatal(err)
	}
	var count int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, target.RunID).Scan(&count); e != nil || count != 0 {
		t.Fatal(count, e)
	}
	if f.calls.Load() != 0 {
		t.Fatal("late worker called provider")
	}
}

func TestProductionCancelledPlaceholderPGPrepareRegisteredFirstIsNeverSettled(t *testing.T) {
	// Ordinary Production uses the same final Run lock without the invocation
	// advisory lock. Exercise a real PrepareAttempt, then a real cancel input.
	a, s, principal, project, create := productionFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	id := create("真实待生成目标")
	spec := productionSpec(id)
	spec.Tasks = spec.Tasks[:1]
	spec.Tasks[0].Recipe = "provider.text"
	p, e := a.Repo.CreateProduction(ctx, uuid.NewString(), Scope{WorkspaceID: principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: principal.UserID, ObjectIDs: []string{id}}, spec)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = a.ProductionReconcile(ctx, ProductionTickInput{PlanID: p.ID}); e != nil {
		t.Fatal(e)
	}
	p, e = a.Repo.Production(ctx, p.ID)
	if e != nil {
		t.Fatal(e)
	}
	target := p.Tasks[0]
	run, e := a.Repo.Transition(ctx, target.RunID, Running, "")
	if e != nil {
		t.Fatal(e)
	}
	at := Attempt{RunID: run.ID, OperationID: run.ID + "-step-0001", Step: 1, Request: gateway.Request{Modality: "text", Count: 1, MaxOutputTokens: 64}}
	// Test-only trigger stops real PrepareAttempt after it has acquired its Run
	// lock and passed admission, immediately before inserting the durable intent.
	blocker, e := s.Pool.Acquire(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer blocker.Release()
	lockKey := time.Now().UnixNano()
	var blockerPID int
	if e = blocker.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&blockerPID); e != nil {
		t.Fatal(e)
	}
	if _, e = blocker.Exec(ctx, `SELECT pg_advisory_lock($1)`, lockKey); e != nil {
		t.Fatal(e)
	}
	defer blocker.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, lockKey)
	ddl := fmt.Sprintf(`CREATE FUNCTION cancel_test_barrier() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_advisory_xact_lock(%d); RETURN NEW; END $$; CREATE TRIGGER cancel_test_barrier BEFORE INSERT ON runtime_attempts FOR EACH ROW EXECUTE FUNCTION cancel_test_barrier()`, lockKey)
	if _, e = s.Pool.Exec(ctx, ddl); e != nil {
		t.Fatal(e)
	}
	prepared := make(chan error, 1)
	go func() {
		own, err := a.Repo.PrepareAttempt(ctx, run, at)
		if err == nil && !own {
			err = fmt.Errorf("attempt not owned")
		}
		prepared <- err
	}()
	waitBlocked := func(blockingPID int) int {
		t.Helper()
		for {
			var pid int
			err := s.Pool.QueryRow(ctx, `SELECT COALESCE((SELECT pid FROM pg_stat_activity WHERE $1=ANY(pg_blocking_pids(pid)) LIMIT 1),0)`, blockingPID).Scan(&pid)
			if err != nil {
				t.Fatal(err)
			}
			if pid != 0 {
				return pid
			}
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case <-time.After(5 * time.Millisecond):
			}
		}
	}
	preparePID := waitBlocked(blockerPID)
	input := ProductionInput{MessageID: uuid.NewString(), PlanID: p.ID, ActorID: principal.UserID, Kind: "cancel", TaskIDs: []string{target.ID}, ExpectedPlanRevision: p.Revision, ExpectedTaskRevisions: map[string]int64{target.ID: target.Revision}}
	cancelled := make(chan error, 1)
	go func() { _, err := a.Repo.AcceptProductionInput(ctx, input); cancelled <- err }()
	_ = waitBlocked(preparePID) // actual cancel UPDATE waits on Prepare's Run lock
	if _, e = blocker.Exec(ctx, `SELECT pg_advisory_unlock($1)`, lockKey); e != nil {
		t.Fatal(e)
	}
	if e = <-prepared; e != nil {
		t.Fatal(e)
	}
	if e = <-cancelled; e != nil {
		t.Fatal(e)
	}
	if _, e = a.ProductionReconcile(ctx, ProductionTickInput{PlanID: p.ID}); e != nil {
		t.Fatal(e)
	}
	after, e := a.Repo.Get(ctx, run.ID)
	if e != nil || after.State != Running || after.Control != "cancel" {
		t.Fatal(after.State, after.Control, e)
	}
	var status string
	var count int
	if e = s.Pool.QueryRow(ctx, `SELECT status FROM runtime_attempts WHERE operation_id=$1`, at.OperationID).Scan(&status); e != nil || status != "dispatching" {
		t.Fatal(status, e)
	}
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_events WHERE run_id=$1 AND event_type='production.cancel_placeholder_settled'`, run.ID).Scan(&count); e != nil || count != 0 {
		t.Fatal(count, e)
	}
	// No Gateway call here: this is a durable admission ordering proof, not a
	// claim that a previously admitted provider operation was cancelled.
}

func TestProductionCancelledPlaceholderPGOriginalInputSettlesAndReplay(t *testing.T) {
	f, p, target, input := cancelledPlaceholderFixture(t)
	ctx := context.Background()
	// Only the unrelated upstream is eligible. No worker or provider is run.
	if _, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: p.ID}); e != nil {
		t.Fatal(e)
	}
	child, e := f.a.Repo.Get(ctx, target.RunID)
	if e != nil {
		t.Fatal(e)
	}
	receipt, e := f.a.Repo.SkillInvocationInput(ctx, f.scope, p.ID, input.MessageID)
	if e != nil || receipt.State != "applied" {
		t.Fatal(receipt, e)
	}
	writeSettingImageWire(t, "cancel-original-input-receipt", receipt)
	writeSettingImageWire(t, "cancel-derived-run", child)
	if child.State != Cancelled || child.Control != "cancel" || child.Step != 0 {
		t.Fatalf("cancelled stage left a queued orphan: state=%s control=%s step=%d", child.State, child.Control, child.Step)
	}
	before := string(marshal(child))
	canonical := string(marshal(receipt))
	if _, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: p.ID}); e != nil {
		t.Fatal(e)
	}
	child, e = f.a.Repo.Get(ctx, target.RunID)
	if e != nil || string(marshal(child)) != before {
		t.Fatal("reconcile replay changed cancelled record", e)
	}
	again, e := f.a.Repo.SkillInvocationInput(ctx, f.scope, p.ID, input.MessageID)
	if e != nil || string(marshal(again)) != canonical {
		t.Fatal("original input receipt overwritten", e)
	}
	var count int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_events WHERE run_id=$1 AND event_type='production.cancel_placeholder_settled'`, target.RunID).Scan(&count); e != nil || count != 1 {
		t.Fatal(count, e)
	}
	if f.calls.Load() != 0 {
		t.Fatal("cancellation called provider")
	}
	var state string
	var raw []byte
	if e = f.s.Pool.QueryRow(ctx, `SELECT state,data FROM runtime_runs WHERE id=$1`, target.RunID).Scan(&state, &raw); e != nil {
		t.Fatal(e)
	}
	var frozen Run
	if json.Unmarshal(raw, &frozen) != nil || frozen.ProductionGeneration != target.Generation || frozen.ProductionTaskID != target.ID {
		t.Fatal("original child identity changed")
	}
}
