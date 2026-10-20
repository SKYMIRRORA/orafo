package workflows

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// Uses real PostgreSQL, real Temporal children and the actual asset command
// sink. No model is called and this is not evidence of model quality.
func TestProductionLiveTemporalParallelAndWorkerRestart(t *testing.T) {
	database, address := os.Getenv("ORAFO_TEST_DATABASE_URL"), os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS")
	if database == "" || address == "" {
		t.Skip("requires actual PostgreSQL and Temporal")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()
	admin, e := pgxpool.New(ctx, database)
	if e != nil {
		t.Fatal(e)
	}
	schema := "production_live_" + uuid.NewString()[:8]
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
	session, e := store.Setup(ctx, "production-live-owner", "production-live-password")
	if e != nil {
		t.Fatal(e)
	}
	p := session.Principal
	project, e := store.CreateProject(ctx, p, "Temporal production test", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	ids := []string{uuid.NewString(), uuid.NewString()}
	spec := harness.ProductionSpec{Goal: "并行原文封装并等待人工验收", MaxConcurrent: 2, Budget: harness.Budget{MaxSteps: 4, MaxOutputTokens: 512, MaxDurationSeconds: 300}}
	for i, id := range ids {
		payload, _ := json.Marshal(domain.Row{"id": id, "type": "note", "title": "实际文稿", "content": "真实原文，封装后仍未自动采纳。"})
		_, e = store.Execute(ctx, p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), SchemaVersion: 1, Type: "entity.create", WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Payload: payload})
		if e != nil {
			t.Fatal(e)
		}
		spec.Tasks = append(spec.Tasks, harness.ProductionTaskSpec{LocalID: id, RoleID: "script_editor", RoleRevision: 1, Recipe: "text.prepare", TargetObjectID: id, Goal: "原文封装，不改写", RequiresReview: i == 0, Budget: harness.Budget{MaxSteps: 1, MaxOutputTokens: 128, MaxDurationSeconds: 120}})
	}
	repo := harness.NewRepository(pool)
	plan, e := repo.CreateProduction(ctx, uuid.NewString(), harness.Scope{WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: p.UserID, ObjectIDs: ids}, spec)
	if e != nil {
		t.Fatal(e)
	}
	assetStore := &assets.Service{Store: store, Root: t.TempDir()}
	acts := &harness.Activities{Repo: repo, SpoolRoot: t.TempDir()}
	acts.Authorize = func(c context.Context, ws, actor, project string) error {
		return store.CheckProject(c, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	}
	var entered, completed atomic.Int32
	barrier := make(chan struct{})
	acts.Sink = func(c context.Context, run harness.Run, op string, file gateway.Artifact) (string, error) {
		if entered.Add(1) == 2 {
			close(barrier)
		}
		select {
		case <-barrier:
		case <-c.Done():
			return "", c.Err()
		}
		_, take, e := assetStore.RegisterOperationInBranchWithProvenance(c, p, project.ID, project.BranchID, run.Scope.ObjectIDs[0], op, file.Name, file.MIME, bytes.NewReader(file.Data), domain.Row(file.Provenance))
		completed.Add(1)
		return "take:" + take.ID, e
	}
	tc, e := client.DialContext(ctx, client.Options{HostPort: address})
	if e != nil {
		t.Fatal(e)
	}
	defer tc.Close()
	queue := "orafo-production-test-" + uuid.NewString()
	makeWorker := func() worker.Worker {
		w := worker.New(tc, queue, worker.Options{WorkerStopTimeout: time.Second, MaxConcurrentActivityExecutionSize: 4})
		RegisterProduction(w, acts)
		return w
	}
	w := makeWorker()
	if e = w.Start(); e != nil {
		t.Fatal(e)
	}
	stopped := false
	defer func() {
		if !stopped {
			w.Stop()
		}
	}()
	execution, e := tc.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: "orafo-production-test-" + plan.ID, TaskQueue: queue}, ProductionWorkflowName, ProductionInput{PlanID: plan.ID})
	if e != nil {
		t.Fatal(e)
	}
	defer tc.TerminateWorkflow(context.Background(), execution.GetID(), "", "isolated test cleanup")
	wait := func(predicate func(harness.ProductionPlan) bool) harness.ProductionPlan {
		t.Helper()
		for {
			current, err := repo.Production(ctx, plan.ID)
			if err != nil {
				t.Fatal(err)
			}
			if predicate(current) {
				return current
			}
			select {
			case <-ctx.Done():
				t.Fatal("timed out waiting for production", ctx.Err())
				return current
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	current := wait(func(p harness.ProductionPlan) bool {
		return len(p.Artifacts) == 2 && p.Tasks[0].State != "running" && p.Tasks[1].State != "running"
	})
	if entered.Load() != 2 || completed.Load() != 2 {
		t.Fatal("tasks did not execute concurrently", entered.Load(), completed.Load())
	}
	w.Stop()
	stopped = true
	var task harness.ProductionTask
	for _, item := range current.Tasks {
		if item.State == "delivered" {
			task = item
		}
	}
	in := harness.ProductionInput{MessageID: uuid.NewString(), PlanID: plan.ID, ActorID: p.UserID, Kind: "accept", TaskIDs: []string{task.ID}, ExpectedPlanRevision: current.Revision, ExpectedTaskRevisions: map[string]int64{task.ID: task.Revision}}
	pending, e := repo.AcceptProductionInput(ctx, in)
	if e != nil {
		t.Fatal(e)
	}
	if pending.Inputs[len(pending.Inputs)-1].Receipt != "received" {
		t.Fatal("stopped worker falsely applied input")
	}
	w = makeWorker()
	if e = w.Start(); e != nil {
		t.Fatal(e)
	}
	stopped = false
	final := wait(func(p harness.ProductionPlan) bool { return p.State == harness.Succeeded })
	if e = execution.Get(ctx, nil); e != nil {
		t.Fatal(e)
	}
	if entered.Load() != 2 || len(final.Artifacts) != 2 || final.Inputs[len(final.Inputs)-1].Receipt != "applied" {
		t.Fatal("worker restart duplicated work or lost receipt")
	}
	var takes, selected int
	if e = pool.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE selected) FROM takes WHERE project_id=$1`, project.ID).Scan(&takes, &selected); e != nil || takes != 2 || selected != 0 {
		t.Fatal("candidate preservation", takes, selected, e)
	}
	history := tc.GetWorkflowHistory(ctx, execution.GetID(), "", false, 0)
	children := 0
	for history.HasNext() {
		event, err := history.Next()
		if err != nil {
			t.Fatal(err)
		}
		if event.GetStartChildWorkflowExecutionInitiatedEventAttributes() != nil {
			children++
		}
	}
	if children != 2 {
		t.Fatal("expected actual child workflow history", children)
	}
	t.Log("real Temporal: 2 actual child workflows overlap at real artifact sink; worker instance stopped/recreated; received input applied after replay; exactly 2 unselected candidates; 0 provider calls")
}
