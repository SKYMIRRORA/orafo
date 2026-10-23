package workflows

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
	"net/http"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// This test uses an actual Temporal service and isolated PostgreSQL schema. The
// HTTP model server is explicitly a mock; it is not live-provider validation.
func TestLiveTemporalWorkerRestartPreservesPauseAndCompletesOnce(t *testing.T) {
	database, temporalAddress := os.Getenv("ORAFO_TEST_DATABASE_URL"), os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS")
	if database == "" || temporalAddress == "" {
		t.Skip("set ORAFO_TEST_DATABASE_URL and ORAFO_TEST_TEMPORAL_ADDRESS")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	admin, e := pgxpool.New(ctx, database)
	if e != nil {
		t.Fatal(e)
	}
	schema := "durable_test_" + uuid.NewString()[:8]
	if _, e = admin.Exec(ctx, `CREATE SCHEMA `+schema); e != nil {
		t.Fatal(e)
	}
	cfg, e := pgxpool.ParseConfig(database)
	if e != nil {
		t.Fatal(e)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer func() {
		pool.Close()
		_, _ = admin.Exec(context.Background(), `DROP SCHEMA `+schema+` CASCADE`)
		admin.Close()
	}()
	// Use the real current schema and project lifecycle. The old three-migration
	// fixture omitted modern admission tables and never reached the workflow.
	store := &data.Store{Pool: pool}
	if e = store.Migrate(ctx, filepath.Join("..", "..", "migrations")); e != nil {
		t.Fatal(e)
	}
	session, e := store.Setup(ctx, "durable-test-owner", "durable-test-local-only")
	if e != nil {
		t.Fatal(e)
	}
	project, e := store.CreateProject(ctx, session.Principal, "Durable worker restart fixture", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	repo := harness.NewRepository(pool)
	run := harness.Run{ID: uuid.NewString(), SessionID: uuid.NewString(), Scope: harness.Scope{WorkspaceID: session.Principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: session.Principal.UserID}, Goal: "MOCK durable restart draft", Modality: "text", Budget: harness.Budget{MaxSteps: 2, MaxImages: 0, MaxOutputTokens: 80, MaxDurationSeconds: 300}}
	if e = repo.Create(ctx, run); e != nil {
		t.Fatal(e)
	}
	pause := harness.Input{MessageID: uuid.NewString(), RunID: run.ID, Kind: "pause", ExpectedPlanRevision: 1}
	if _, e = repo.AcceptInput(ctx, pause); e != nil {
		t.Fatal(e)
	}
	var providerCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		providerCalls.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": "MOCK DURABLE RESULT"}}}, "usage": map[string]int{"prompt_tokens": 3, "completion_tokens": 4}})
	}))
	defer server.Close()
	acts := &harness.Activities{Repo: repo, Gateway: &gateway.Gateway{Text: gateway.Channel{Endpoint: server.URL, Model: "test-only", APIKey: "test-only", AllowHTTP: true}, Client: server.Client()}, Authorize: func(context.Context, string, string, string) error { return nil }, SpoolRoot: t.TempDir(), Sink: func(context.Context, harness.Run, string, gateway.Artifact) (string, error) {
		return "test:candidate-registered", nil
	}}
	tc, e := client.DialContext(ctx, client.Options{HostPort: temporalAddress})
	if e != nil {
		t.Fatal(e)
	}
	defer tc.Close()
	queue := "orafo-durable-test-" + uuid.NewString()
	makeWorker := func() worker.Worker {
		w := worker.New(tc, queue, worker.Options{WorkerStopTimeout: time.Second})
		w.RegisterWorkflowWithOptions(Creative, workflow.RegisterOptions{Name: WorkflowName})
		w.RegisterActivityWithOptions(acts.Inspect, activity.RegisterOptions{Name: "RuntimeInspect"})
		w.RegisterActivityWithOptions(acts.SetState, activity.RegisterOptions{Name: "RuntimeSetState"})
		w.RegisterActivityWithOptions(acts.ExecuteStep, activity.RegisterOptions{Name: "RuntimeExecuteStep"})
		return w
	}
	startWorker := func() func() {
		if os.Getenv("ORAFO_TEST_PROCESS_RESTART") == "true" {
			ready := filepath.Join(t.TempDir(), "ready")
			logs, e := os.Create(filepath.Join(t.TempDir(), "worker.log"))
			if e != nil {
				t.Fatal(e)
			}
			cmd := exec.Command(os.Args[0], "-test.run=^TestWorkerProcessHelper$", "-test.v")
			cmd.Env = append(os.Environ(), "ORAFO_TEST_WORKER_CHILD=true", "ORAFO_TEST_WORKER_SCHEMA="+schema, "ORAFO_TEST_WORKER_QUEUE="+queue, "ORAFO_TEST_WORKER_READY="+ready, "ORAFO_TEST_PROVIDER_URL="+server.URL, "ORAFO_TEST_SPOOL_ROOT="+acts.SpoolRoot)
			cmd.Stdout = logs
			cmd.Stderr = logs
			if e = cmd.Start(); e != nil {
				logs.Close()
				t.Fatal(e)
			}
			var once sync.Once
			stop := func() {
				t.Helper()
				once.Do(func() {
					killErr := cmd.Process.Kill()
					waitErr := cmd.Wait()
					closeErr := logs.Close()
					if killErr != nil {
						t.Errorf("kill owned worker %d: %v (wait: %v)", cmd.Process.Pid, killErr, waitErr)
						return
					}
					var exitErr *exec.ExitError
					if !errors.As(waitErr, &exitErr) {
						t.Errorf("killed worker %d did not report an unsuccessful exit: %v", cmd.Process.Pid, waitErr)
						return
					}
					state := cmd.ProcessState
					if state == nil || exitErr.ProcessState != state || state.Pid() != cmd.Process.Pid || state.Success() {
						t.Errorf("killed worker %d has inconsistent wait state: %v", cmd.Process.Pid, state)
						return
					}
					termination := "SIGKILL"
					if runtime.GOOS == "windows" {
						// Go's Windows Kill uses TerminateProcess with exit code 1.
						termination = "TerminateProcess"
						if !state.Exited() || state.ExitCode() != 1 {
							t.Errorf("worker %d lacks forced Windows termination: %s", state.Pid(), state)
							return
						}
					} else if state.Exited() || state.ExitCode() != -1 || state.String() != "signal: "+os.Kill.String() {
						// Match the actual forced signal, not merely any failed child.
						t.Errorf("worker %d lacks SIGKILL termination: %s", state.Pid(), state)
						return
					}
					if closeErr != nil {
						t.Errorf("close killed worker %d log: %v", state.Pid(), closeErr)
						return
					}
					proof, err := json.Marshal(map[string]any{
						"original_run_id": run.ID, "schema": schema, "task_queue": queue,
						"parent_pid": os.Getpid(), "child_pid": state.Pid(), "goos": runtime.GOOS,
						"kill_succeeded": true, "wait_reaped": true, "termination": termination,
						"process_state": state.String(), "exit_code": state.ExitCode(),
					})
					if err != nil {
						t.Errorf("encode worker termination proof: %v", err)
						return
					}
					t.Logf("DURABLE_WORKER_OS_KILL_PROOF %s", proof)
				})
			}
			t.Cleanup(stop)
			for {
				if _, err := os.Stat(ready); err == nil {
					break
				}
				select {
				case <-ctx.Done():
					stop()
					t.Fatal("child worker startup timed out")
				case <-time.After(50 * time.Millisecond):
				}
			}
			return stop
		}
		w := makeWorker()
		if e := w.Start(); e != nil {
			t.Fatal(e)
		}
		return w.Stop
	}
	firstStop := startWorker()
	started, e := tc.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: "orafo-test-" + run.ID, TaskQueue: queue}, WorkflowName, CreativeInput{RunID: run.ID})
	if e != nil {
		firstStop()
		t.Fatal(e)
	}
	waitState := func(expected harness.State) {
		t.Helper()
		for {
			current, e := repo.Get(ctx, run.ID)
			if e != nil {
				t.Fatal(e)
			}
			if current.State == expected {
				return
			}
			select {
			case <-ctx.Done():
				t.Fatalf("waiting for %s, last %s: %v", expected, current.State, ctx.Err())
			case <-time.After(50 * time.Millisecond):
			}
		}
	}
	waitState(harness.Paused)
	firstStop()
	if providerCalls.Load() != 0 {
		t.Fatal("paused worker made provider request")
	}
	secondStop := startWorker()
	defer secondStop()
	if e = tc.SignalWorkflow(ctx, started.GetID(), "", SignalName, "late-result-observation"); e != nil {
		t.Fatal(e)
	}
	time.Sleep(200 * time.Millisecond)
	current, e := repo.Get(ctx, run.ID)
	if e != nil || current.State != harness.Paused || providerCalls.Load() != 0 {
		t.Fatal("restart or late event cleared pause")
	}
	resume := harness.Input{MessageID: uuid.NewString(), RunID: run.ID, Kind: "resume", ExpectedPlanRevision: 1}
	if _, e = repo.AcceptInput(ctx, resume); e != nil {
		t.Fatal(e)
	}
	if e = tc.SignalWorkflow(ctx, started.GetID(), "", SignalName, resume.MessageID); e != nil {
		t.Fatal(e)
	}
	if e = started.Get(ctx, nil); e != nil {
		t.Fatal(e)
	}
	waitState(harness.Succeeded)
	if providerCalls.Load() != 1 {
		t.Fatalf("provider was called %d times", providerCalls.Load())
	}
	receipt, e := repo.Input(ctx, resume.MessageID)
	if e != nil || receipt.Receipt != "applied" {
		t.Fatal("resume lacks durable applied receipt")
	}
	t.Logf("actual Temporal service + PostgreSQL: workflow %s survived worker replacement; OS process kill=%s; one explicit mock provider request; pause preserved", started.GetID(), os.Getenv("ORAFO_TEST_PROCESS_RESTART"))
}

// Invoked only as a disposable child process by the explicit process-restart test.
func TestWorkerProcessHelper(t *testing.T) {
	if os.Getenv("ORAFO_TEST_WORKER_CHILD") != "true" {
		return
	}
	ctx := context.Background()
	cfg, e := pgxpool.ParseConfig(os.Getenv("ORAFO_TEST_DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = os.Getenv("ORAFO_TEST_WORKER_SCHEMA")
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	tc, e := client.Dial(client.Options{HostPort: os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS")})
	if e != nil {
		t.Fatal(e)
	}
	defer tc.Close()
	acts := &harness.Activities{Repo: harness.NewRepository(pool), Gateway: &gateway.Gateway{Text: gateway.Channel{Endpoint: os.Getenv("ORAFO_TEST_PROVIDER_URL"), Model: "test-only", APIKey: "test-only", AllowHTTP: true}, Client: &http.Client{Timeout: 5 * time.Second}}, Authorize: func(context.Context, string, string, string) error { return nil }, SpoolRoot: os.Getenv("ORAFO_TEST_SPOOL_ROOT"), Sink: func(context.Context, harness.Run, string, gateway.Artifact) (string, error) {
		return "test:candidate-registered", nil
	}}
	w := worker.New(tc, os.Getenv("ORAFO_TEST_WORKER_QUEUE"), worker.Options{WorkerStopTimeout: time.Second})
	w.RegisterWorkflowWithOptions(Creative, workflow.RegisterOptions{Name: WorkflowName})
	w.RegisterActivityWithOptions(acts.Inspect, activity.RegisterOptions{Name: "RuntimeInspect"})
	w.RegisterActivityWithOptions(acts.SetState, activity.RegisterOptions{Name: "RuntimeSetState"})
	w.RegisterActivityWithOptions(acts.ExecuteStep, activity.RegisterOptions{Name: "RuntimeExecuteStep"})
	if e = w.Start(); e != nil {
		t.Fatal(e)
	}
	defer w.Stop()
	if e = os.WriteFile(os.Getenv("ORAFO_TEST_WORKER_READY"), []byte("ready"), 0600); e != nil {
		t.Fatal(e)
	}
	select {}
}
