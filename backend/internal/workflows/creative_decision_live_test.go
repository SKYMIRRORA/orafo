package workflows

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
)

func TestCreativeDecisionLiveTemporalIndependentGateRestartAndSingleAttempt(t *testing.T) {
	database, address := os.Getenv("ORAFO_TEST_DATABASE_URL"), os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS")
	if database == "" || address == "" {
		t.Skip("requires isolated real PostgreSQL and Temporal")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	admin, e := pgxpool.New(ctx, database)
	if e != nil {
		t.Fatal(e)
	}
	schema := "decision_live_" + uuid.NewString()[:8]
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
	session, e := store.Setup(ctx, "decision-live-owner", "decision-live-test-only")
	if e != nil {
		t.Fatal(e)
	}
	principal := session.Principal
	project, e := store.CreateProject(ctx, principal, "实际方向决策工作流", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	scope := harness.Scope{WorkspaceID: principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: principal.UserID}
	ids := []string{uuid.NewString(), uuid.NewString()}
	scope.ObjectIDs = ids
	for _, id := range ids {
		payload, _ := json.Marshal(domain.Row{"id": id, "type": "note", "title": "创作目标", "content": "已写明的实际内容"})
		if _, e = store.Execute(ctx, principal, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), SchemaVersion: 1, Type: "entity.create", WorkspaceID: principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: principal.UserID}, Payload: payload}); e != nil {
			t.Fatal(e)
		}
	}
	var calls atomic.Int32
	var seen atomic.Value
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var request map[string]any
		_ = json.NewDecoder(r.Body).Decode(&request)
		b, _ := json.Marshal(request)
		seen.Store(string(b))
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"真实合成HTTP候选，保留冷蓝与柔光。"},"finish_reason":"stop"}],"usage":{"prompt_tokens":15,"completion_tokens":12}}`))
	}))
	defer provider.Close()
	g := &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL, Model: "synthetic-decision", APIKey: "test-only", AllowHTTP: true}, Client: provider.Client()}
	repo := harness.NewRepository(pool)
	acts := &harness.Activities{Repo: repo, Gateway: g, SpoolRoot: t.TempDir()}
	acts.Authorize = func(c context.Context, ws, actor, project string) error {
		return store.CheckProject(c, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	}
	assetStore := &assets.Service{Store: store, Root: t.TempDir()}
	acts.Sink = func(c context.Context, run harness.Run, op string, file gateway.Artifact) (string, error) {
		_, take, e := assetStore.RegisterOperationInBranchWithProvenance(c, principal, project.ID, project.BranchID, run.Scope.ObjectIDs[0], op, file.Name, file.MIME, bytes.NewReader(file.Data), domain.Row(file.Provenance))
		return "take:" + take.ID, e
	}
	budget := harness.Budget{MaxSteps: 1, MaxOutputTokens: 256, MaxDurationSeconds: 120}
	spec := harness.ProductionSpec{Goal: "各自明确决定，兄弟不互相阻塞", MaxConcurrent: 2, Budget: harness.Budget{MaxSteps: 2, MaxOutputTokens: 512, MaxDurationSeconds: 180}, Tasks: []harness.ProductionTaskSpec{
		{LocalID: "direction", RoleID: "script_editor", RoleRevision: 1, Recipe: "provider.text", TargetObjectID: ids[0], Goal: "按两项确认方向写短试样", RequiresReview: true, CreativeMatters: []string{"visual.palette", "visual.lighting"}, Budget: budget},
		{LocalID: "independent", RoleID: "script_editor", RoleRevision: 1, Recipe: "text.prepare", TargetObjectID: ids[1], Goal: "封装已有原文", Budget: budget}}}
	p, e := repo.CreateProduction(ctx, uuid.NewString(), scope, spec)
	if e != nil {
		t.Fatal(e)
	}
	var target harness.ProductionTask
	for _, v := range p.Tasks {
		if v.Spec.LocalID == "direction" {
			target = v
		}
	}
	tc, e := client.DialContext(ctx, client.Options{HostPort: address})
	if e != nil {
		t.Fatal(e)
	}
	defer tc.Close()
	queue := "orafo-decisions-" + uuid.NewString()
	makeWorker := func() worker.Worker {
		w := worker.New(tc, queue, worker.Options{WorkerStopTimeout: time.Second})
		RegisterProduction(w, acts)
		w.RegisterWorkflowWithOptions(Creative, workflow.RegisterOptions{Name: WorkflowName})
		w.RegisterActivityWithOptions(acts.Inspect, activity.RegisterOptions{Name: "RuntimeInspect"})
		w.RegisterActivityWithOptions(acts.SetState, activity.RegisterOptions{Name: "RuntimeSetState"})
		w.RegisterActivityWithOptions(acts.ExecuteStep, activity.RegisterOptions{Name: "RuntimeExecuteStep"})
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
	parent, e := tc.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: "decision-plan-" + p.ID, TaskQueue: queue}, ProductionWorkflowName, ProductionInput{PlanID: p.ID})
	if e != nil {
		t.Fatal(e)
	}
	defer tc.TerminateWorkflow(context.Background(), parent.GetID(), parent.GetRunID(), "isolated test cleanup")
	wait := func(condition func(harness.ProductionPlan) bool) harness.ProductionPlan {
		t.Helper()
		for {
			v, err := repo.Production(ctx, p.ID)
			if err != nil {
				t.Fatal(err)
			}
			if condition(v) {
				return v
			}
			select {
			case <-ctx.Done():
				t.Fatalf("plan did not reach expected state: %+v", v)
			case <-time.After(20 * time.Millisecond):
			}
		}
	}
	pending := wait(func(v harness.ProductionPlan) bool {
		normal, blocked := false, false
		for _, v := range v.Tasks {
			normal = normal || (v.Spec.LocalID == "independent" && v.State == "accepted")
			blocked = blocked || (v.ID == target.ID && strings.HasPrefix(v.Reason, "DECISION_REQUIRED"))
		}
		return normal && blocked
	})
	if calls.Load() != 0 || pending.Revision != p.Revision {
		t.Fatal("missing question called provider or mutated plan")
	}
	w.Stop()
	stopped = true
	for i, matter := range []string{"visual.palette", "visual.lighting"} {
		label := "冷蓝"
		if i == 1 {
			label = "柔光"
		}
		c := harness.CreativeCommandV1{SchemaVersion: 1, MessageID: uuid.NewString(), BranchID: scope.BranchID, RequestID: uuid.NewString(), Action: "create", Create: &harness.CreativeCreateV1{PlanID: p.ID, ExpectedPlanRevision: p.Revision, TaskID: target.ID, ExpectedTaskRevision: target.Revision, Matter: matter, Question: "确认本项方向", Options: []harness.CreativeOptionV1{{ID: uuid.NewString(), Label: label, Description: "作者提出", Value: label, EvidenceTakeIDs: []string{}}, {ID: uuid.NewString(), Label: "另一方向", Description: "作者提出", Value: "不同处理", EvidenceTakeIDs: []string{}}}, Profile: harness.CreativeProfileV1{Mode: "human-required", DeciderID: scope.ActorID}}}
		receipt, err := repo.ExecuteCreativeCommand(ctx, scope, c)
		if err != nil || receipt.State != "accepted" {
			t.Fatal(receipt, err)
		}
		v := receipt.Record
		choose := harness.CreativeCommandV1{SchemaVersion: 1, MessageID: uuid.NewString(), BranchID: scope.BranchID, RequestID: v.ID, ExpectedRevision: v.Revision, ExpectedPlanRevision: p.Revision, ExpectedTaskRevision: target.Revision, ExpectedProfileRevision: v.ProfileRevision, Action: "choose", OptionID: v.Options[0].ID, Reason: "作者明确确认"}
		receipt, err = repo.ExecuteCreativeCommand(ctx, scope, choose)
		if err != nil || receipt.State != "accepted" {
			t.Fatal(receipt, err)
		}
		if i == 0 {
			tick, err := acts.ProductionReconcile(ctx, harness.ProductionTickInput{PlanID: p.ID})
			if err != nil || len(tick.Dispatch) != 0 {
				t.Fatal("one answer bypassed second question", tick, err)
			}
		}
	}
	w = makeWorker()
	if e = w.Start(); e != nil {
		t.Fatal(e)
	}
	stopped = false
	delivered := wait(func(v harness.ProductionPlan) bool {
		for _, t := range v.Tasks {
			if t.ID == target.ID {
				return t.State == "delivered"
			}
		}
		return false
	})
	if calls.Load() != 1 {
		t.Fatal("expected one original provider POST", calls.Load())
	}
	prompt, _ := seen.Load().(string)
	if !strings.Contains(prompt, "冷蓝") || !strings.Contains(prompt, "柔光") {
		t.Fatal("actual HTTP omitted confirmed choices")
	}
	var attempts, consumptions, selected int
	if e = pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_attempts WHERE run_id=$1),(SELECT count(*) FROM creative_decision_consumptions WHERE run_id=$1),(SELECT count(*) FROM takes WHERE entity_id=$2 AND selected)`, target.RunID, ids[0]).Scan(&attempts, &consumptions, &selected); e != nil || attempts != 1 || consumptions != 2 || selected != 0 {
		t.Fatal(attempts, consumptions, selected, e)
	}
	for _, v := range delivered.Tasks {
		if v.ID == target.ID {
			target = v
		}
	}
	if _, e = repo.AcceptProductionInput(ctx, harness.ProductionInput{MessageID: uuid.NewString(), PlanID: p.ID, ActorID: scope.ActorID, Kind: "accept", TaskIDs: []string{target.ID}, ExpectedPlanRevision: delivered.Revision, ExpectedTaskRevisions: map[string]int64{target.ID: target.Revision}}); e != nil {
		t.Fatal(e)
	}
	if e = parent.Get(ctx, nil); e != nil {
		t.Fatal(e)
	}
	if calls.Load() != 1 {
		t.Fatal("human review reissued provider")
	}
	t.Logf("real PG/Temporal parent %s: independent sibling accepted before choices; worker stopped/restarted; two matters consumed by one Attempt/one synthetic HTTP POST; explicit review preserved; no Take adoption", parent.GetID())
}
