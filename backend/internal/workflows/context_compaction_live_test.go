package workflows

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
	"net/http"
	"net/http/httptest"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Real isolated PostgreSQL and Temporal. The history and provider are synthetic;
// the injected crash is precisely after durable projection publication, before
// PrepareAttempt. No model credentials or external provider are used.
func TestContextCompactionLiveTemporalPublicationCrashAndResume(t *testing.T) {
	database, address := os.Getenv("ORAFO_TEST_DATABASE_URL"), os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS")
	if database == "" || address == "" {
		t.Skip("requires isolated PostgreSQL and Temporal")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
	defer cancel()
	admin, e := pgxpool.New(ctx, database)
	if e != nil {
		t.Fatal(e)
	}
	schema := "context_live_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	if _, e = admin.Exec(ctx, "CREATE SCHEMA "+schema); e != nil {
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
		admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
	}()
	store := &data.Store{Pool: pool}
	if e = store.Migrate(ctx, filepath.Join("..", "..", "migrations")); e != nil {
		t.Fatal(e)
	}
	session, e := store.Setup(ctx, "context-live-owner", "context-live-local-only")
	if e != nil {
		t.Fatal(e)
	}
	p := session.Principal
	project, e := store.CreateProject(ctx, p, "Isolated context recovery", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	entity := uuid.NewString()
	payload, _ := json.Marshal(domain.Row{"id": entity, "type": "note", "title": "Original output", "content": ""})
	if _, e = store.Execute(ctx, p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), SchemaVersion: 1, Type: "entity.create", WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Payload: payload}); e != nil {
		t.Fatal(e)
	}
	scope := harness.Scope{WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: p.UserID, ObjectIDs: []string{entity}, AllowGeneration: true, AllowedTools: []string{"memory.search", "skill.load", "context.resource.read"}}
	repo := harness.NewRepository(pool)
	for i := 0; i < 66; i++ {
		key, value := fmt.Sprintf("other-%03d", i), fmt.Sprintf("unused preference %03d", i)
		if i == 0 {
			key, value = "tone", "姓名林岚，拒绝红色，不要自动采用"
		}
		if _, e = repo.CreateMemory(ctx, harness.MemoryEntry{ID: uuid.NewString(), WorkspaceID: p.WorkspaceID, ProjectID: project.ID, ActorID: p.UserID, Kind: "preference", Predicate: key, Value: value, Source: "synthetic explicit preference", Status: "confirmed"}); e != nil {
			t.Fatal(e)
		}
	}
	run := harness.Run{ID: uuid.NewString(), SessionID: uuid.NewString(), Scope: scope, Goal: "姓名林岚，拒绝红色；待办核对来源。", Modality: "text", Mode: "delegate", Budget: harness.Budget{MaxSteps: 12, MaxOutputTokens: 512, MaxDurationSeconds: 600}, PlanRevision: 1, ContextPolicy: &harness.ContextPolicyV1{SchemaVersion: 1, Algorithm: "context-extractive-v1"}}
	if e = repo.Create(ctx, run); e != nil {
		t.Fatal(e)
	}
	if _, e = repo.Transition(ctx, run.ID, harness.Running, ""); e != nil {
		t.Fatal(e)
	}
	for step := 1; step <= 6; step++ {
		run, e = repo.Get(ctx, run.ID)
		if e != nil {
			t.Fatal(e)
		}
		call := gateway.ToolCall{ID: uuid.NewString(), Type: "function"}
		call.Function.Name = "memory_search"
		call.Function.Arguments = `{"query":"tone"}`
		msg, e := repo.ExecuteReadTool(ctx, run, call)
		if e != nil {
			t.Fatal(e)
		}
		op := fmt.Sprintf("%s-step-%04d", run.ID, step)
		if _, e = pool.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render) VALUES($1,$2,$3,'dispatching','{}','{"messages":[],"sources":[],"memoryIds":[]}')`, op, run.ID, step); e != nil {
			t.Fatal(e)
		}
		if _, e = pool.Exec(ctx, `INSERT INTO runtime_budget(operation_id,run_id,token_limit,status) VALUES($1,$2,512,'reserved')`, op, run.ID); e != nil {
			t.Fatal(e)
		}
		if e = repo.Settle(ctx, harness.Attempt{OperationID: op, RunID: run.ID, Step: step, Status: "succeeded", Result: gateway.Result{Text: "仍待人工核对", ToolCalls: []gateway.ToolCall{call}, ToolMessages: []gateway.Message{msg}, Outcome: "success"}}); e != nil {
			t.Fatal(e)
		}
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var body struct {
			Messages []gateway.Message `json:"messages"`
		}
		if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
			t.Error(e)
		}
		raw, _ := json.Marshal(body.Messages)
		if !bytes.Contains(raw, []byte("林岚")) || !bytes.Contains(raw, []byte("context-memory-reference")) {
			t.Error("actual projection absent")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"LOCAL SYNTHETIC recovered candidate"}}],"usage":{"prompt_tokens":9,"completion_tokens":5}}`))
	}))
	defer server.Close()
	g := &gateway.Gateway{Text: gateway.Channel{Endpoint: server.URL, Model: "context-local-mock", APIKey: "test-only", AllowHTTP: true}, Client: server.Client()}
	assetStore := &assets.Service{Store: store, Root: t.TempDir()}
	acts := &harness.Activities{Repo: repo, Gateway: g, SpoolRoot: t.TempDir()}
	acts.Authorize = func(c context.Context, ws, actor, project string) error {
		return store.CheckProject(c, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	}
	acts.Sink = func(c context.Context, r harness.Run, op string, file gateway.Artifact) (string, error) {
		_, take, e := assetStore.RegisterOperationInBranchWithProvenance(c, p, project.ID, project.BranchID, entity, op, file.Name, file.MIME, bytes.NewReader(file.Data), domain.Row(file.Provenance))
		return "take:" + take.ID, e
	}
	tc, e := client.DialContext(ctx, client.Options{HostPort: address})
	if e != nil {
		t.Fatal(e)
	}
	defer tc.Close()
	taskQueue := "context-test-" + uuid.NewString()
	workflowID := "context-test-" + run.ID
	defer tc.TerminateWorkflow(context.Background(), workflowID, "", "isolated test cleanup")
	var firstID, firstDigest string
	makeWorker := func(inject bool) worker.Worker {
		w := worker.New(tc, taskQueue, worker.Options{WorkerStopTimeout: time.Second})
		w.RegisterWorkflowWithOptions(Creative, workflow.RegisterOptions{Name: WorkflowName})
		w.RegisterActivityWithOptions(acts.Inspect, activity.RegisterOptions{Name: "RuntimeInspect"})
		w.RegisterActivityWithOptions(acts.SetState, activity.RegisterOptions{Name: "RuntimeSetState"})
		w.RegisterActivityWithOptions(func(c context.Context, in harness.StepInput) (harness.StepResult, error) {
			if !inject {
				return acts.ExecuteStep(c, in)
			}
			current, e := repo.Get(c, in.RunID)
			if e != nil {
				return harness.StepResult{}, e
			}
			mem, pin, e := repo.RetrieveStepMemories(c, current, in.Step)
			if e != nil {
				return harness.StepResult{}, e
			}
			base, e := harness.Compile(current.Prompt, current.Goal, mem, 24000)
			if e != nil {
				return harness.StepResult{}, e
			}
			harness.BindMemoryRetrieval(&base, pin)
			if e = repo.BindHistoryMemoryRetrievals(c, current, in.Step, &base); e != nil {
				return harness.StepResult{}, e
			}
			projection, e := repo.ProjectContext(c, current, in.Step, base)
			if e != nil {
				return harness.StepResult{}, e
			}
			if projection.ContextSnapshot == nil {
				return harness.StepResult{}, errors.New("test history did not compact")
			}
			firstID, firstDigest = projection.ContextSnapshot.ID, projection.ContextSnapshot.Digest
			return harness.StepResult{}, errors.New("synthetic crash after durable publication before provider admission")
		}, activity.RegisterOptions{Name: "RuntimeExecuteStep"})
		return w
	}
	w := makeWorker(true)
	if e = w.Start(); e != nil {
		t.Fatal(e)
	}
	running := true
	defer func() {
		if running {
			w.Stop()
		}
	}()
	execution, e := tc.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: workflowID, TaskQueue: taskQueue}, WorkflowName, CreativeInput{RunID: run.ID})
	if e != nil {
		t.Fatal(e)
	}
	waitState := func(state harness.State) harness.Run {
		t.Helper()
		for {
			current, e := repo.Get(ctx, run.ID)
			if e != nil {
				t.Fatal(e)
			}
			if current.State == state {
				return current
			}
			select {
			case <-ctx.Done():
				t.Fatalf("state timeout %s: %v", current.State, ctx.Err())
				return current
			case <-time.After(75 * time.Millisecond):
			}
		}
	}
	current := waitState(harness.Interrupted)
	w.Stop()
	running = false
	var count int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1 AND step=7`, run.ID).Scan(&count)
	if count != 0 || calls.Load() != 0 || firstID == "" {
		t.Fatal("crash crossed admission")
	}
	original, e := repo.ContextSnapshot(ctx, scope, run.ID, firstID)
	if e != nil || original.Digest != firstDigest {
		t.Fatal(e)
	}
	input := harness.Input{MessageID: uuid.NewString(), RunID: run.ID, Kind: "resume", ExpectedPlanRevision: current.PlanRevision}
	if _, e = repo.AcceptInput(ctx, input); e != nil {
		t.Fatal(e)
	}
	w = makeWorker(false)
	if e = w.Start(); e != nil {
		t.Fatal(e)
	}
	running = true
	if e = tc.SignalWorkflow(ctx, workflowID, execution.GetRunID(), SignalName, input.MessageID); e != nil {
		t.Fatal(e)
	}
	final := waitState(harness.Succeeded)
	if e = execution.Get(ctx, nil); e != nil {
		t.Fatal(e)
	}
	if final.ID != run.ID || final.Step != 7 || calls.Load() != 1 {
		t.Fatal("resume regenerated history", final.Step, calls.Load())
	}
	old, e := repo.ContextSnapshot(ctx, scope, run.ID, firstID)
	if e != nil || old.Digest != firstDigest {
		t.Fatal("original immutable projection changed", e)
	}
	attempt, e := repo.Attempt(ctx, fmt.Sprintf("%s-step-0007", run.ID))
	if e != nil || attempt.Render.ContextSnapshot == nil || len(attempt.Result.ArtifactRefs) != 1 {
		t.Fatal("receipt", e)
	}
	// The explicit resume is a new applied input: it must be represented by a
	// newly fenced projection, while the earlier record stays immutable.
	if attempt.Render.ContextSnapshot.ID == firstID {
		t.Fatal("resume receipt omitted from source fence")
	}
	var snapshots int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM runtime_context_snapshots WHERE run_id=$1`, run.ID).Scan(&snapshots)
	if snapshots != 2 {
		t.Fatal("unexpected repeat compaction", snapshots)
	}
	t.Logf("actualTemporal=true workerRestart=true injectedBoundaryFault=true sameRun=true finalStep=%d snapshots=%d mockProviderPOSTs=%d", final.Step, snapshots, calls.Load())
}
