package harness

import (
	"context"
	"testing"

	"github.com/stretchr/testify/mock"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/mocks"
)

// TestDispatchOnceCancelBeforeStartStillExecutesAndClosedSignalDrains covers two outbox orders.
// A start row always calls ExecuteWorkflow, even when control is already cancel: the workflow's first
// inspect ends the run as cancelled before any step or provider call (see
// workflows.TestCancelBeforeFirstInspectBecomesCancelledWithoutProviderCall), so the run never stays
// queued. A NotFound signal drains without closing that run's start row, and later starts still drain.
func TestDispatchOnceCancelBeforeStartStillExecutesAndClosedSignalDrains(t *testing.T) {
	repo := testRepository(t)
	ctx := context.Background()
	var started []string
	tc := &mocks.Client{}
	tc.On("SignalWorkflow", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(serviceerror.NewNotFound("workflow execution not found"))
	tc.On("ExecuteWorkflow", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil, nil).Run(func(args mock.Arguments) {
		started = append(started, args.Get(1).(client.StartWorkflowOptions).ID)
	})
	svc := NewService(repo.Pool, tc, nil)

	// Cancel is durable on the run before either outbox row is dispatched. The signal id is smaller,
	// so DispatchOnce handles it while the start for that same run is still undelivered.
	early := testRun(t, repo)
	if _, e := repo.Pool.Exec(ctx, `DELETE FROM runtime_outbox WHERE run_id=$1`, early.ID); e != nil {
		t.Fatal(e)
	}
	if _, e := repo.Pool.Exec(ctx, `UPDATE runtime_runs SET control='cancel' WHERE id=$1`, early.ID); e != nil {
		t.Fatal(e)
	}
	if _, e := repo.Pool.Exec(ctx, `INSERT INTO runtime_outbox(run_id,kind,message_id) VALUES($1,'signal','cancel-early')`, early.ID); e != nil {
		t.Fatal(e)
	}
	if _, e := repo.Pool.Exec(ctx, `INSERT INTO runtime_outbox(run_id,kind) VALUES($1,'start')`, early.ID); e != nil {
		t.Fatal(e)
	}
	var earlySignal, earlyStart int64
	if e := repo.Pool.QueryRow(ctx, `SELECT id FROM runtime_outbox WHERE run_id=$1 AND kind='signal'`, early.ID).Scan(&earlySignal); e != nil {
		t.Fatal(e)
	}
	if e := repo.Pool.QueryRow(ctx, `SELECT id FROM runtime_outbox WHERE run_id=$1 AND kind='start'`, early.ID).Scan(&earlyStart); e != nil {
		t.Fatal(e)
	}
	if earlySignal >= earlyStart {
		t.Fatal("fixture put the cancel after its start")
	}
	afterEarly := testRun(t, repo)
	started = nil
	drainDispatch(t, svc, ctx)
	if !containsWorkflow(started, early.ID) {
		t.Fatal("cancel before start left the run without a workflow to cancel it", started)
	}
	if !containsWorkflow(started, afterEarly.ID) {
		t.Fatal("later start stayed behind the early cancel", started)
	}
	assertOutboxDrained(t, repo, ctx)

	// Normal id order: the start row is older, and the run is already cancelled.
	queued := testRun(t, repo)
	if _, e := repo.Pool.Exec(ctx, `UPDATE runtime_runs SET control='cancel' WHERE id=$1`, queued.ID); e != nil {
		t.Fatal(e)
	}
	if _, e := repo.Pool.Exec(ctx, `INSERT INTO runtime_outbox(run_id,kind,message_id) VALUES($1,'signal','cancel-queued')`, queued.ID); e != nil {
		t.Fatal(e)
	}
	var queuedStart, queuedSignal int64
	if e := repo.Pool.QueryRow(ctx, `SELECT id FROM runtime_outbox WHERE run_id=$1 AND kind='start' AND delivered_at IS NULL`, queued.ID).Scan(&queuedStart); e != nil {
		t.Fatal(e)
	}
	if e := repo.Pool.QueryRow(ctx, `SELECT id FROM runtime_outbox WHERE run_id=$1 AND kind='signal'`, queued.ID).Scan(&queuedSignal); e != nil {
		t.Fatal(e)
	}
	if queuedStart >= queuedSignal {
		t.Fatal("fixture put the queued start after its cancel")
	}
	afterQueued := testRun(t, repo)
	started = nil
	drainDispatch(t, svc, ctx)
	if !containsWorkflow(started, queued.ID) {
		t.Fatal("cancelled run with the older start row did not call ExecuteWorkflow", started)
	}
	if !containsWorkflow(started, afterQueued.ID) {
		t.Fatal("later start stayed behind the queued cancel", started)
	}
	assertOutboxDrained(t, repo, ctx)

	// The workflow already closed: its start is delivered, and Temporal reports NotFound for the signal.
	closed := testRun(t, repo)
	if _, e := repo.Pool.Exec(ctx, `UPDATE runtime_runs SET control='cancel' WHERE id=$1`, closed.ID); e != nil {
		t.Fatal(e)
	}
	if _, e := repo.Pool.Exec(ctx, `UPDATE runtime_outbox SET delivered_at=now() WHERE run_id=$1 AND kind='start'`, closed.ID); e != nil {
		t.Fatal(e)
	}
	if _, e := repo.Pool.Exec(ctx, `INSERT INTO runtime_outbox(run_id,kind,message_id) VALUES($1,'signal','cancel-closed')`, closed.ID); e != nil {
		t.Fatal(e)
	}
	afterClosed := testRun(t, repo)
	started = nil
	drainDispatch(t, svc, ctx)
	if containsWorkflow(started, closed.ID) {
		t.Fatal("closed workflow was started again", started)
	}
	if !containsWorkflow(started, afterClosed.ID) {
		t.Fatal("next start stayed behind the closed-workflow signal", started)
	}
	var closedDelivered bool
	if e := repo.Pool.QueryRow(ctx, `SELECT delivered_at IS NOT NULL FROM runtime_outbox WHERE run_id=$1 AND kind='signal'`, closed.ID).Scan(&closedDelivered); e != nil || !closedDelivered {
		t.Fatal("signal for a closed workflow stayed undelivered", closedDelivered, e)
	}
	assertOutboxDrained(t, repo, ctx)
}

func drainDispatch(t *testing.T, svc *Service, ctx context.Context) {
	t.Helper()
	for i := 0; i < 8; i++ {
		if e := svc.DispatchOnce(ctx); e != nil {
			t.Fatal(e)
		}
		var n int
		if e := svc.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_outbox WHERE delivered_at IS NULL`).Scan(&n); e != nil {
			t.Fatal(e)
		}
		if n == 0 {
			return
		}
	}
	t.Fatal("outbox did not drain")
}

func assertOutboxDrained(t *testing.T, repo *Repository, ctx context.Context) {
	t.Helper()
	var n int
	if e := repo.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_outbox WHERE delivered_at IS NULL`).Scan(&n); e != nil || n != 0 {
		t.Fatal("undelivered outbox rows", n, e)
	}
}

func TestDispatchOnceClosedInterruptedResumeStartsSameWorkflow(t *testing.T) {
	repo := testRepository(t)
	ctx := context.Background()
	var started []string
	tc := &mocks.Client{}
	tc.On("SignalWorkflow", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(serviceerror.NewNotFound("workflow execution not found"))
	tc.On("ExecuteWorkflow", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil, nil).Run(func(args mock.Arguments) {
		started = append(started, args.Get(1).(client.StartWorkflowOptions).ID)
	})
	svc := NewService(repo.Pool, tc, nil)

	closed := testRun(t, repo)
	if _, e := repo.Pool.Exec(ctx, `UPDATE runtime_runs SET state='interrupted', control='' WHERE id=$1`, closed.ID); e != nil {
		t.Fatal(e)
	}
	if _, e := repo.Pool.Exec(ctx, `UPDATE runtime_outbox SET delivered_at=now() WHERE run_id=$1 AND kind='start'`, closed.ID); e != nil {
		t.Fatal(e)
	}
	if _, e := repo.Pool.Exec(ctx, `INSERT INTO runtime_inputs(message_id,run_id,kind,text,expected_plan_revision) VALUES('resume-closed',$1,'resume','',$2)`, closed.ID, closed.PlanRevision); e != nil {
		t.Fatal(e)
	}
	if _, e := repo.Pool.Exec(ctx, `INSERT INTO runtime_outbox(run_id,kind,message_id) VALUES($1,'signal','resume-closed')`, closed.ID); e != nil {
		t.Fatal(e)
	}
	started = nil
	drainDispatch(t, svc, ctx)
	if countWorkflow(started, closed.ID) != 1 {
		t.Fatal("closed interrupted resume did not start the same workflow once", started)
	}
	assertOutboxDrained(t, repo, ctx)

	unknown := testRun(t, repo)
	if _, e := repo.Pool.Exec(ctx, `UPDATE runtime_runs SET state='waiting_external' WHERE id=$1`, unknown.ID); e != nil {
		t.Fatal(e)
	}
	if _, e := repo.Pool.Exec(ctx, `UPDATE runtime_outbox SET delivered_at=now() WHERE run_id=$1 AND kind='start'`, unknown.ID); e != nil {
		t.Fatal(e)
	}
	if _, e := repo.Pool.Exec(ctx, `INSERT INTO runtime_inputs(message_id,run_id,kind,text,expected_plan_revision) VALUES('resume-unknown',$1,'resume','',$2)`, unknown.ID, unknown.PlanRevision); e != nil {
		t.Fatal(e)
	}
	if _, e := repo.Pool.Exec(ctx, `INSERT INTO runtime_outbox(run_id,kind,message_id) VALUES($1,'signal','resume-unknown')`, unknown.ID); e != nil {
		t.Fatal(e)
	}
	started = nil
	drainDispatch(t, svc, ctx)
	if countWorkflow(started, unknown.ID) != 0 {
		t.Fatal("unknown result was started again", started)
	}
	assertOutboxDrained(t, repo, ctx)

	held := testRun(t, repo)
	if _, e := repo.Pool.Exec(ctx, `UPDATE runtime_runs SET state='interrupted', control='cancel' WHERE id=$1`, held.ID); e != nil {
		t.Fatal(e)
	}
	if _, e := repo.Pool.Exec(ctx, `UPDATE runtime_outbox SET delivered_at=now() WHERE run_id=$1 AND kind='start'`, held.ID); e != nil {
		t.Fatal(e)
	}
	if _, e := repo.Pool.Exec(ctx, `INSERT INTO runtime_inputs(message_id,run_id,kind,text,expected_plan_revision) VALUES('resume-cancel',$1,'resume','',$2)`, held.ID, held.PlanRevision); e != nil {
		t.Fatal(e)
	}
	if _, e := repo.Pool.Exec(ctx, `INSERT INTO runtime_outbox(run_id,kind,message_id) VALUES($1,'signal','resume-cancel')`, held.ID); e != nil {
		t.Fatal(e)
	}
	started = nil
	drainDispatch(t, svc, ctx)
	if countWorkflow(started, held.ID) != 0 {
		t.Fatal("cancelled interrupted run was started again", started)
	}
	assertOutboxDrained(t, repo, ctx)

	early := testRun(t, repo)
	if _, e := repo.Pool.Exec(ctx, `DELETE FROM runtime_outbox WHERE run_id=$1`, early.ID); e != nil {
		t.Fatal(e)
	}
	if _, e := repo.Pool.Exec(ctx, `UPDATE runtime_runs SET state='interrupted', control='' WHERE id=$1`, early.ID); e != nil {
		t.Fatal(e)
	}
	if _, e := repo.Pool.Exec(ctx, `INSERT INTO runtime_inputs(message_id,run_id,kind,text,expected_plan_revision) VALUES('resume-early',$1,'resume','',$2)`, early.ID, early.PlanRevision); e != nil {
		t.Fatal(e)
	}
	if _, e := repo.Pool.Exec(ctx, `INSERT INTO runtime_outbox(run_id,kind,message_id) VALUES($1,'signal','resume-early')`, early.ID); e != nil {
		t.Fatal(e)
	}
	if _, e := repo.Pool.Exec(ctx, `INSERT INTO runtime_outbox(run_id,kind) VALUES($1,'start')`, early.ID); e != nil {
		t.Fatal(e)
	}
	started = nil
	drainDispatch(t, svc, ctx)
	if countWorkflow(started, early.ID) != 1 {
		t.Fatal("resume before the original start opened an extra workflow", started)
	}
	assertOutboxDrained(t, repo, ctx)
}

func countWorkflow(started []string, runID string) int {
	want := "orafo-run-" + runID
	n := 0
	for _, id := range started {
		if id == want {
			n++
		}
	}
	return n
}

func containsWorkflow(started []string, runID string) bool {
	want := "orafo-run-" + runID
	for _, id := range started {
		if id == want {
			return true
		}
	}
	return false
}
