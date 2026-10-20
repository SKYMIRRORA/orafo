package workflows

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	enums "go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
	"orafo/internal/data"
	"orafo/internal/gateway"
	"orafo/internal/harness"
)

// A real Temporal/PG queue regression. The HTTP model and sink are explicit
// local fixtures; this validates scheduling and Run persistence, not AI output.
func TestTemporalFourLongActivitiesDoNotCloseTwoQueuedRuns(t *testing.T) {
	database, address := os.Getenv("ORAFO_TEST_DATABASE_URL"), os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS")
	if database == "" || address == "" || os.Getenv("ORAFO_TEST_CONTROL_QUEUE_185S") != "true" {
		t.Skip("requires isolated PG/Temporal and explicit ORAFO_TEST_CONTROL_QUEUE_185S=true (holds four slots for 185s)")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	admin, err := pgxpool.New(ctx, database)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := "control_queue_" + uuid.NewString()[:8]
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE") }()
	config, err := pgxpool.ParseConfig(database)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	store := &data.Store{Pool: pool}
	if err = store.Migrate(ctx, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	session, err := store.Setup(ctx, "control-queue-fixture", "control-queue-test-only-password")
	if err != nil {
		t.Fatal(err)
	}
	project, err := store.CreateProject(ctx, session.Principal, "Control queue fixture", "blank", "")
	if err != nil {
		t.Fatal(err)
	}
	repo := harness.NewRepository(pool)
	var providerCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		providerCalls.Add(1)
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": "MOCK queued completion"}, "finish_reason": "stop"}}})
	}))
	defer server.Close()
	acts := &harness.Activities{Repo: repo, Gateway: &gateway.Gateway{Text: gateway.Channel{Endpoint: server.URL, Model: "local-queue-fixture", APIKey: "test-only", AllowHTTP: true}, Client: server.Client()}, SpoolRoot: t.TempDir(), Authorize: func(c context.Context, _, _, id string) error { return store.CheckProject(c, session.Principal, id) }, Sink: func(context.Context, harness.Run, string, gateway.Artifact) (string, error) {
		return "test:queue-result", nil
	}}
	options := client.Options{HostPort: address, Namespace: os.Getenv("ORAFO_TEST_TEMPORAL_NAMESPACE")}
	if options.Namespace == "" {
		options.Namespace = "default"
	}
	tc, err := client.DialContext(ctx, options)
	if err != nil {
		t.Fatal(err)
	}
	defer tc.Close()
	queue := "orafo-control-queue-test-" + uuid.NewString()
	runs := make([]harness.Run, 6)
	held := map[string]bool{}
	for i := range runs {
		runs[i] = harness.Run{ID: uuid.NewString(), SessionID: uuid.NewString(), Scope: harness.Scope{WorkspaceID: session.Principal.WorkspaceID, ActorID: session.Principal.UserID, ProjectID: project.ID, BranchID: project.BranchID, AllowGeneration: true}, Goal: "MOCK queue test", Modality: "text", Mode: "delegate", Budget: harness.Budget{MaxSteps: 1, MaxOutputTokens: 128, MaxDurationSeconds: 600}}
		if err = repo.Create(ctx, runs[i]); err != nil {
			t.Fatal(err)
		}
		if i < 4 {
			held[runs[i].ID] = true
		}
	}
	release, entered := make(chan struct{}), make(chan string, 4)
	var releaseOnce sync.Once
	defer releaseOnce.Do(func() { close(release) })
	var current, maximum atomic.Int32
	execute := func(c context.Context, input harness.StepInput) (harness.StepResult, error) {
		if held[input.RunID] {
			now := current.Add(1)
			defer current.Add(-1)
			for old := maximum.Load(); now > old && !maximum.CompareAndSwap(old, now); old = maximum.Load() {
			}
			entered <- input.RunID
			activity.RecordHeartbeat(c, "test-held-slot")
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for wait := true; wait; {
				select {
				case <-release:
					wait = false
				case <-ticker.C:
					activity.RecordHeartbeat(c, "test-held-slot")
				case <-c.Done():
					return harness.StepResult{}, c.Err()
				}
			}
		}
		return acts.ExecuteStep(c, input)
	}
	w := worker.New(tc, queue, worker.Options{MaxConcurrentActivityExecutionSize: 4, MaxConcurrentWorkflowTaskExecutionSize: 8, WorkerStopTimeout: time.Second})
	w.RegisterWorkflowWithOptions(Creative, workflow.RegisterOptions{Name: WorkflowName})
	w.RegisterActivityWithOptions(acts.Inspect, activity.RegisterOptions{Name: "RuntimeInspect"})
	w.RegisterActivityWithOptions(acts.SetState, activity.RegisterOptions{Name: "RuntimeSetState"})
	w.RegisterActivityWithOptions(execute, activity.RegisterOptions{Name: "RuntimeExecuteStep"})
	if err = w.Start(); err != nil {
		t.Fatal(err)
	}
	defer w.Stop()
	executions := make([]client.WorkflowRun, 6)
	for i, run := range runs {
		executions[i], err = tc.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: "control-queue-test-" + run.ID, TaskQueue: queue}, WorkflowName, CreativeInput{RunID: run.ID})
		if err != nil {
			t.Fatal(err)
		}
		if i < 4 {
			select {
			case <-entered:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
		}
	}
	if current.Load() != 4 || maximum.Load() != 4 {
		t.Fatal("test did not occupy exactly four activity slots")
	}
	for _, index := range []int{4, 5} {
		info, err := tc.DescribeWorkflowExecution(ctx, executions[index].GetID(), executions[index].GetRunID())
		if err != nil {
			t.Fatal(err)
		}
		if info.WorkflowExecutionInfo.Status != enums.WORKFLOW_EXECUTION_STATUS_RUNNING {
			t.Fatal("queued workflow already closed")
		}
	}
	t.Log("Four real worker slots held; fifth/sixth database Runs queued. Waiting beyond previous 180-second timeout.")
	start := time.Now()
	for time.Since(start) < 185*time.Second {
		timer := time.NewTimer(5 * time.Second)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			t.Fatal(ctx.Err())
		}
		for _, index := range []int{4, 5} {
			run, err := repo.Get(ctx, runs[index].ID)
			if err != nil || run.State != harness.Queued {
				t.Fatal("queued Run changed before any slot was released", run.State, err)
			}
			info, err := tc.DescribeWorkflowExecution(ctx, executions[index].GetID(), executions[index].GetRunID())
			if err != nil || info.WorkflowExecutionInfo.Status != enums.WORKFLOW_EXECUTION_STATUS_RUNNING {
				t.Fatal("queue wait closed workflow while DB stayed queued", err)
			}
		}
		if elapsed := int(time.Since(start).Seconds()); elapsed%30 < 5 {
			t.Logf("queued workflows remain RUNNING after %ds", elapsed)
		}
	}
	var queuedAttempts int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=ANY($1)`, []string{runs[4].ID, runs[5].ID}).Scan(&queuedAttempts); err != nil || queuedAttempts != 0 {
		t.Fatal("queue wait dispatched provider", queuedAttempts, err)
	}
	for _, index := range []int{4, 5} {
		it := tc.GetWorkflowHistory(ctx, executions[index].GetID(), executions[index].GetRunID(), false, enums.HISTORY_EVENT_FILTER_TYPE_ALL_EVENT)
		for it.HasNext() {
			event, err := it.Next()
			if err != nil {
				t.Fatal(err)
			}
			if event.EventType == enums.EVENT_TYPE_ACTIVITY_TASK_TIMED_OUT || event.EventType == enums.EVENT_TYPE_WORKFLOW_EXECUTION_FAILED {
				t.Fatal("queued control activity expired", event.EventType)
			}
		}
	}
	// Cancel one queued original Run before it obtains a slot. Inspect must
	// apply that input when finally scheduled, without a provider attempt.
	cancelInput := harness.Input{MessageID: uuid.NewString(), RunID: runs[4].ID, Kind: "cancel", ExpectedPlanRevision: 1}
	if _, err := repo.AcceptInput(ctx, cancelInput); err != nil {
		t.Fatal(err)
	}
	if err := tc.SignalWorkflow(ctx, executions[4].GetID(), executions[4].GetRunID(), SignalName, cancelInput.MessageID); err != nil {
		t.Fatal(err)
	}
	releaseOnce.Do(func() { close(release) })
	for i, execution := range executions {
		if err := execution.Get(ctx, nil); err != nil {
			t.Fatalf("workflow %d failed after releasing slots: %v", i+1, err)
		}
		run, err := repo.Get(ctx, runs[i].ID)
		want := harness.Succeeded
		if i == 4 {
			want = harness.Cancelled
		}
		if err != nil || run.State != want {
			t.Fatal("finished workflow left nonterminal DB Run", run.State, err)
		}
		var attempts int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, run.ID).Scan(&attempts); err != nil {
			t.Fatal(err)
		}
		wantAttempts := 1
		if i == 4 {
			wantAttempts = 0
		}
		if attempts != wantAttempts {
			t.Fatal("queued completion/cancellation changed original attempt cardinality", i, attempts)
		}
	}
	if providerCalls.Load() != 5 {
		t.Fatal("duplicate or missing model request", providerCalls.Load())
	}
	t.Logf("Held four slots for %s; queued fifth/sixth stayed RUNNING+queued, then fifth cancelled with zero attempts and sixth succeeded once; exactly five local HTTP calls; queue=%s", time.Since(start).Round(time.Second), queue)
	if directory := os.Getenv("ORAFO_QUEUE_TEST_EVIDENCE_DIR"); directory != "" {
		if err := os.MkdirAll(directory, 0700); err != nil {
			t.Fatal(err)
		}
		report := map[string]any{"checkedAt": time.Now().UTC().Format(time.RFC3339Nano), "holdSeconds": time.Since(start).Seconds(), "maxActivitySlots": maximum.Load(), "queuedRuns": 2, "queuedAttemptsBeforeRelease": queuedAttempts, "providerCalls": providerCalls.Load(), "statesAfterCompletion": "5 succeeded, 1 cancelled with zero attempts", "taskQueue": queue, "namespace": options.Namespace, "realPostgres": true, "realTemporal": true, "provider": "local httptest fixture", "productionServiceActions": []string{}}
		encoded, _ := json.MarshalIndent(report, "", "  ")
		if err := os.WriteFile(filepath.Join(directory, "control-queue-regression.json"), encoded, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
