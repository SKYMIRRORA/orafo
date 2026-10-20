package workflows

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
)

func TestProductionCancelledPlaceholderLiveTemporalLateChildNoProvider(t *testing.T) {
	database, address := os.Getenv("ORAFO_TEST_DATABASE_URL"), os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS")
	if database == "" || address == "" {
		t.Skip("requires isolated real PostgreSQL and Temporal")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	admin, e := pgxpool.New(ctx, database)
	if e != nil {
		t.Fatal(e)
	}
	schema := "cancel_live_" + uuid.NewString()[:8]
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
	session, e := store.Setup(ctx, "cancel-live-owner", "cancel-live-test-only")
	if e != nil {
		t.Fatal(e)
	}
	principal := session.Principal
	project, e := store.CreateProject(ctx, principal, "真实迟到工作流取消收尾测试", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	id := uuid.NewString()
	payload, _ := json.Marshal(domain.Row{"id": id, "type": "note", "title": "目标", "content": "仅合成测试来源"})
	if _, e = store.Execute(ctx, principal, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), SchemaVersion: 1, Type: "entity.create", WorkspaceID: principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: principal.UserID}, Payload: payload}); e != nil {
		t.Fatal(e)
	}
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Error(w, "cancelled placeholder must not dispatch", 500)
	}))
	defer provider.Close()
	g := &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL, Model: "synthetic-never-called", APIKey: "test-only", AllowHTTP: true}, Client: provider.Client()}
	repo := harness.NewRepository(pool)
	acts := &harness.Activities{Repo: repo, Gateway: g, SpoolRoot: t.TempDir()}
	acts.Authorize = func(c context.Context, ws, actor, project string) error {
		return store.CheckProject(c, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	}
	budget := harness.Budget{MaxSteps: 1, MaxOutputTokens: 128, MaxDurationSeconds: 120}
	spec := harness.ProductionSpec{Goal: "明确取消后不生成", MaxConcurrent: 1, Budget: budget, Tasks: []harness.ProductionTaskSpec{{LocalID: "text", RoleID: "script_editor", RoleRevision: 1, Recipe: "provider.text", TargetObjectID: id, Goal: "不应被派发", Budget: budget}}}
	p, e := repo.CreateProduction(ctx, uuid.NewString(), harness.Scope{WorkspaceID: principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: principal.UserID, ObjectIDs: []string{id}}, spec)
	if e != nil {
		t.Fatal(e)
	}
	target := p.Tasks[0]
	input := harness.ProductionInput{MessageID: uuid.NewString(), PlanID: p.ID, ActorID: principal.UserID, Kind: "cancel", TaskIDs: []string{target.ID}, ExpectedPlanRevision: p.Revision, ExpectedTaskRevisions: map[string]int64{target.ID: target.Revision}}
	if _, e = repo.AcceptProductionInput(ctx, input); e != nil {
		t.Fatal(e)
	}
	tick, e := acts.ProductionReconcile(ctx, harness.ProductionTickInput{PlanID: p.ID})
	if e != nil || !tick.Done || len(tick.Dispatch) != 0 {
		t.Fatal(tick, e)
	}
	run, e := repo.Get(ctx, target.RunID)
	if e != nil || run.State != harness.Cancelled {
		t.Fatal(run.State, e)
	}
	originalResult, _ := json.Marshal(run.Result)
	tc, e := client.DialContext(ctx, client.Options{HostPort: address})
	if e != nil {
		t.Fatal(e)
	}
	defer tc.Close()
	queue := "orafo-cancel-late-" + uuid.NewString()
	w := worker.New(tc, queue, worker.Options{WorkerStopTimeout: time.Second})
	RegisterProduction(w, acts)
	w.RegisterWorkflowWithOptions(Creative, workflow.RegisterOptions{Name: WorkflowName})
	w.RegisterActivityWithOptions(acts.Inspect, activity.RegisterOptions{Name: "RuntimeInspect"})
	w.RegisterActivityWithOptions(acts.SetState, activity.RegisterOptions{Name: "RuntimeSetState"})
	w.RegisterActivityWithOptions(acts.ExecuteStep, activity.RegisterOptions{Name: "RuntimeExecuteStep"})
	if e = w.Start(); e != nil {
		t.Fatal(e)
	}
	defer w.Stop()
	// A genuinely late ProductionTask starts its real Creative child. There was
	// no workflow probe or marker: database terminal state fences the child.
	late, e := tc.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: "orafo-production-task-" + run.ID, TaskQueue: queue}, ProductionTaskWorkflowName, harness.ProductionDispatch{TaskID: target.ID, RunID: run.ID, Generation: target.Generation, Provider: true})
	if e != nil {
		t.Fatal(e)
	}
	if e = late.Get(ctx, nil); e != nil {
		t.Fatal(e)
	}
	iter := tc.GetWorkflowHistory(ctx, "orafo-run-"+run.ID, "", false, enumspb.HISTORY_EVENT_FILTER_TYPE_ALL_EVENT)
	inspects, executes := 0, 0
	for iter.HasNext() {
		event, e := iter.Next()
		if e != nil {
			t.Fatal(e)
		}
		if v := event.GetActivityTaskScheduledEventAttributes(); v != nil {
			switch v.ActivityType.Name {
			case "RuntimeInspect":
				inspects++
			case "RuntimeExecuteStep":
				executes++
			}
		}
	}
	if inspects != 1 || executes != 0 || calls.Load() != 0 {
		t.Fatal("late child dispatched", inspects, executes, calls.Load())
	}
	after, e := repo.Get(ctx, run.ID)
	afterResult, _ := json.Marshal(after.Result)
	if e != nil || after.State != harness.Cancelled || string(originalResult) != string(afterResult) {
		t.Fatal("late finish changed provider receipt", after.State, e)
	}
	var attempts, budgets int
	if e = pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_attempts WHERE run_id=$1),(SELECT count(*) FROM runtime_budget WHERE run_id=$1)`, run.ID).Scan(&attempts, &budgets); e != nil || attempts != 0 || budgets != 0 {
		t.Fatal(attempts, budgets, e)
	}
	t.Logf("real Temporal late ProductionTask/Creative completed; workflow=%s child=orafo-run-%s RuntimeInspect=1 ExecuteStep=0; attempts=0 budgets=0 HTTP=0; original provider Run.result unchanged", late.GetID(), run.ID)
}
