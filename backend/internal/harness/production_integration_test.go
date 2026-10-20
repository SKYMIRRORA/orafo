package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func productionFixture(t *testing.T) (*Activities, *data.Store, data.Principal, domain.Project, func(string) string) {
	t.Helper()
	url := os.Getenv("ORAFO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("real PostgreSQL required")
	}
	ctx := context.Background()
	admin, e := pgxpool.New(ctx, url)
	if e != nil {
		t.Fatal(e)
	}
	schema := "production_" + uuid.NewString()[:8]
	if _, e = admin.Exec(ctx, "CREATE SCHEMA "+schema); e != nil {
		t.Fatal(e)
	}
	cfg, e := pgxpool.ParseConfig(url)
	if e != nil {
		t.Fatal(e)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { pool.Close(); admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); admin.Close() })
	s := &data.Store{Pool: pool}
	if e = s.Migrate(ctx, filepath.Join("..", "..", "migrations")); e != nil {
		t.Fatal(e)
	}
	session, e := s.Setup(ctx, "production-owner", "production-test-password")
	if e != nil {
		t.Fatal(e)
	}
	p := session.Principal
	project, e := s.CreateProject(ctx, p, "production integration fixture", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	assetStore := &assets.Service{Store: s, Root: t.TempDir()}
	a := &Activities{Repo: NewRepository(pool), Gateway: gateway.FromEnv(), SpoolRoot: t.TempDir()}
	a.Authorize = func(c context.Context, ws, actor, project string) error {
		return productionAuthority(c, pool, Scope{WorkspaceID: ws, ProjectID: project, BranchID: ""}, actor, true)
	}
	// Authority uses each Run's branch through Activities.guard; this fixture
	// callback performs fresh role/project checks without inventing membership.
	a.Authorize = func(c context.Context, ws, actor, project string) error {
		var role string
		e := pool.QueryRow(c, `SELECT role FROM memberships WHERE workspace_id::text=$1 AND user_id::text=$2 AND disabled_at IS NULL`, ws, actor).Scan(&role)
		if e != nil || role != "owner" && role != "editor" {
			return &RuntimeError{"AUTH_REVOKED", "role revoked"}
		}
		return s.CheckProject(c, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	}
	a.Sink = func(c context.Context, run Run, op string, file gateway.Artifact) (string, error) {
		if e := a.Authorize(c, run.Scope.WorkspaceID, run.Scope.ActorID, run.Scope.ProjectID); e != nil {
			return "", e
		}
		pr := data.Principal{WorkspaceID: run.Scope.WorkspaceID, UserID: run.Scope.ActorID, Role: "owner"}
		_, take, e := assetStore.RegisterOperationInBranchWithProvenance(c, pr, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ObjectIDs[0], op, file.Name, file.MIME, bytes.NewReader(file.Data), domain.Row(file.Provenance))
		return "take:" + take.ID, e
	}
	a.LoadAsset = func(c context.Context, scope Scope, id string) ([]byte, error) {
		path, e := assetStore.Resolve(c, p, id)
		if e != nil {
			return nil, e
		}
		return os.ReadFile(path)
	}
	create := func(content string) string {
		id := uuid.NewString()
		body, _ := json.Marshal(domain.Row{"id": id, "type": "note", "title": "文稿", "content": content})
		_, e := s.Execute(ctx, p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), Type: "entity.create", SchemaVersion: 1, WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Payload: body})
		if e != nil {
			t.Fatal(e)
		}
		return id
	}
	return a, s, p, project, create
}

func TestProductionCorrectionCASLateOutputAndBriefFence(t *testing.T) {
	a, s, p, project, create := productionFixture(t)
	ctx := context.Background()
	id := create("冻结的旧原文")
	scope := Scope{WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: p.UserID, ObjectIDs: []string{id}}
	revision := int64(1)
	a.Repo.LoadBrief = func(context.Context, Scope) (domain.BriefInputSnapshot, error) {
		return domain.BriefInputSnapshot{BriefID: "fixture-brief", Revision: revision, Ready: true, Text: "确认需求", Revisions: map[string]int64{"brief": revision}}, nil
	}
	plan, e := a.Repo.CreateProduction(ctx, uuid.NewString(), scope, productionSpec(id))
	if e != nil {
		t.Fatal(e)
	}
	tick, e := a.ProductionReconcile(ctx, ProductionTickInput{PlanID: plan.ID})
	if e != nil {
		t.Fatal(e)
	}
	plan, _ = a.Repo.Production(ctx, plan.ID)
	task := plan.Tasks[0]
	baseSink := a.Sink
	entered := make(chan struct{})
	release := make(chan struct{})
	a.Sink = func(c context.Context, r Run, op string, f gateway.Artifact) (string, error) {
		close(entered)
		select {
		case <-release:
		case <-c.Done():
			return "", c.Err()
		}
		return baseSink(c, r, op, f)
	}
	settled := make(chan error, 1)
	go func() { _, e := a.ProductionExecuteLocal(ctx, tick.Dispatch[0]); settled <- e }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("local tool did not reach sink")
	}
	correction := ProductionInput{MessageID: uuid.NewString(), PlanID: plan.ID, ActorID: p.UserID, Kind: "correct", TaskIDs: []string{task.ID}, ExpectedPlanRevision: plan.Revision, ExpectedTaskRevisions: map[string]int64{task.ID: task.Revision}, Changes: map[string]ProductionTaskChange{task.ID: {Goal: "仅修订这一子目标", ExpectedObjectRevision: task.Frozen.ObjectRevision}}}
	if _, e = a.Repo.AcceptProductionInput(ctx, correction); e != nil {
		t.Fatal(e)
	}
	if _, e = a.ProductionReconcile(ctx, ProductionTickInput{PlanID: plan.ID, ActiveRuns: []string{task.RunID}}); e != nil {
		t.Fatal(e)
	}
	close(release)
	if e = <-settled; e != nil {
		t.Fatal(e)
	}
	plan, _ = a.Repo.Production(ctx, plan.ID)
	if plan.Revision != 2 || plan.Tasks[0].Generation != 2 || len(plan.Artifacts) != 1 || plan.Artifacts[0].Disposition != "retained_previous_direction" {
		t.Fatal("late output overwrote new direction", plan)
	}
	if _, e = a.Repo.CreateProduction(ctx, plan.ID, scope, productionSpec(id)); e != nil {
		t.Fatal("creation replay after plan revision", e)
	}
	run, _ := a.Repo.Get(ctx, plan.Tasks[0].RunID)
	revision = 2
	if e = a.Repo.checkBrief(ctx, run); e == nil {
		t.Fatal("changed Brief interpretation admitted")
	}
	before := plan.Tasks[0]
	correction.MessageID = uuid.NewString()
	correction.ExpectedPlanRevision = plan.Revision
	correction.ExpectedTaskRevisions = map[string]int64{before.ID: before.Revision}
	correction.Changes[before.ID] = ProductionTaskChange{ExpectedObjectRevision: before.Frozen.ObjectRevision}
	if _, e = a.Repo.AcceptProductionInput(ctx, correction); e != nil {
		t.Fatal(e)
	}
	// A real domain command changes source after the controller's reviewed base.
	body, _ := json.Marshal(domain.Row{"id": id, "content": "人工新版本"})
	_, e = s.Execute(ctx, p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), Type: "entity.update", SchemaVersion: 1, WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: []string{id}}, ExpectedRevisions: map[string]int64{id: before.Frozen.ObjectRevision}, Payload: body})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = a.ProductionReconcile(ctx, ProductionTickInput{PlanID: plan.ID}); e != nil {
		t.Fatal(e)
	}
	plan, _ = a.Repo.Production(ctx, plan.ID)
	last := plan.Inputs[len(plan.Inputs)-1]
	if last.Receipt != "rejected" || plan.Revision != 2 || plan.Tasks[0].Generation != 2 {
		t.Fatal("CAS silently adopted newer source", last, plan.Revision)
	}
	t.Log("real PG: late output retained under original generation, original create request remains idempotent, revised Brief fenced, source changes after input receipt reject atomically")
}
func productionSpec(ids ...string) ProductionSpec {
	s := ProductionSpec{Goal: "整理可验收文稿", MaxConcurrent: 2, Budget: Budget{MaxSteps: 16, MaxOutputTokens: 4096, MaxDurationSeconds: 600}}
	for i, id := range ids {
		s.Tasks = append(s.Tasks, ProductionTaskSpec{LocalID: []string{"opening", "closing", "third", "fourth"}[i], RoleID: "script_editor", RoleRevision: 1, Recipe: "text.prepare", TargetObjectID: id, Goal: "固定原文生成候选", RequiresReview: true, Budget: Budget{MaxSteps: 1, MaxOutputTokens: 128, MaxDurationSeconds: 300}})
	}
	return s
}
func TestProductionPostgresParallelPreservationHandoffAndCAS(t *testing.T) {
	a, s, p, project, create := productionFixture(t)
	ctx := context.Background()
	first, second, third := create("首段真实文稿"), create(""), create("尾段真实文稿")
	scope := Scope{WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: p.UserID, ObjectIDs: []string{first, second, third}}
	spec := productionSpec(first, second, third)
	spec.Tasks[2].DependsOn = []string{"opening"}
	plan, e := a.Repo.CreateProduction(ctx, uuid.NewString(), scope, spec)
	if e != nil {
		t.Fatal(e)
	}
	same, e := a.Repo.CreateProduction(ctx, plan.ID, scope, spec)
	if e != nil || same.RunID != plan.RunID {
		t.Fatal("create replay", e)
	}
	tick, e := a.ProductionReconcile(ctx, ProductionTickInput{PlanID: plan.ID})
	if e != nil || len(tick.Dispatch) != 2 {
		t.Fatalf("parallel dispatch %+v %v", tick, e)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, d := range tick.Dispatch {
		wg.Add(1)
		go func(d ProductionDispatch) { defer wg.Done(); _, e := a.ProductionExecuteLocal(ctx, d); errs <- e }(d)
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	plan, e = a.Repo.Production(ctx, plan.ID)
	if e != nil {
		t.Fatal(e)
	}
	byLocal := func(local string) ProductionTask {
		t.Helper()
		for _, task := range plan.Tasks {
			if task.Spec.LocalID == local {
				return task
			}
		}
		t.Fatal(local)
		return ProductionTask{}
	}
	good, bad, dependent := byLocal("opening"), byLocal("closing"), byLocal("third")
	if good.State != "delivered" || bad.State != "failed" || dependent.State != "queued" {
		t.Fatalf("sibling states: %s %s %s", good.State, bad.State, dependent.State)
	}
	var count int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE entity_id=$1`, first).Scan(&count); e != nil || count != 1 {
		t.Fatal("candidate count", count, e)
	}
	input := func(kind string, task ProductionTask, change map[string]ProductionTaskChange, returns map[string]ProductionReturn) ProductionInput {
		return ProductionInput{MessageID: uuid.NewString(), PlanID: plan.ID, ActorID: p.UserID, Kind: kind, TaskIDs: []string{task.ID}, ExpectedPlanRevision: plan.Revision, ExpectedTaskRevisions: map[string]int64{task.ID: task.Revision}, Changes: change, Returns: returns}
	}
	accept := input("accept", good, nil, nil)
	plan, e = a.Repo.AcceptProductionInput(ctx, accept)
	if e != nil {
		t.Fatal(e)
	}
	if plan.Inputs[0].Receipt != "received" {
		t.Fatal("receipt falsely applied before worker")
	}
	tick, e = a.ProductionReconcile(ctx, ProductionTickInput{PlanID: plan.ID})
	if e != nil || len(tick.Dispatch) != 1 || tick.Dispatch[0].TaskID != dependent.ID {
		t.Fatal("dependency admission", tick, e)
	}
	if _, e = a.ProductionExecuteLocal(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	plan, _ = a.Repo.Production(ctx, plan.ID)
	bad = byLocal("closing")
	takeover := input("takeover", bad, nil, nil)
	if _, e = a.Repo.AcceptProductionInput(ctx, takeover); e != nil {
		t.Fatal(e)
	}
	if _, e = a.ProductionReconcile(ctx, ProductionTickInput{PlanID: plan.ID}); e != nil {
		t.Fatal(e)
	}
	plan, _ = a.Repo.Production(ctx, plan.ID)
	bad = byLocal("closing")
	if bad.State != "human_owned" || len(plan.Handoffs) != 1 || plan.Handoffs[0].Package["base"] == nil {
		t.Fatal("real handoff missing", bad.State)
	}
	missing := input("return", bad, nil, map[string]ProductionReturn{bad.ID: {ExpectedObjectRevision: bad.Frozen.ObjectRevision, Note: "我完成了"}})
	if _, e = a.Repo.AcceptProductionInput(ctx, missing); e != nil {
		t.Fatal(e)
	}
	a.ProductionReconcile(ctx, ProductionTickInput{PlanID: plan.ID})
	plan, _ = a.Repo.Production(ctx, plan.ID)
	bad = byLocal("closing")
	if bad.State != "human_owned" || bad.Reason == "" {
		t.Fatal("text-only return incorrectly completed")
	}
	run, _ := a.Repo.Get(ctx, bad.RunID)
	ref, e := a.Sink(ctx, run, "human-return-fixture", gateway.Artifact{Name: "人工修订.md", MIME: "text/markdown", Data: []byte("实际人工交回内容")})
	if e != nil {
		t.Fatal(e)
	}
	ret := input("return", bad, nil, map[string]ProductionReturn{bad.ID: {ExpectedObjectRevision: bad.Frozen.ObjectRevision, ArtifactRefs: []string{ref}}})
	if _, e = a.Repo.AcceptProductionInput(ctx, ret); e != nil {
		t.Fatal(e)
	}
	a.ProductionReconcile(ctx, ProductionTickInput{PlanID: plan.ID})
	plan, _ = a.Repo.Production(ctx, plan.ID)
	bad = byLocal("closing")
	if bad.State != "delivered" || bad.Generation != 2 {
		t.Fatal("verified return not delivered", bad)
	}
	// No operation above selected a Take or changed a Clip.
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE selected AND project_id=$1`, project.ID).Scan(&count); e != nil || count != 0 {
		t.Fatal("automatic adoption", count, e)
	}
	stale := input("accept", bad, nil, nil)
	stale.ExpectedTaskRevisions[bad.ID]--
	if _, e = a.Repo.AcceptProductionInput(ctx, stale); e == nil {
		t.Fatal("stale task revision accepted")
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET role='reviewer' WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = a.Repo.AcceptProductionInput(ctx, input("accept", bad, nil, nil)); e == nil {
		t.Fatal("reviewer admitted production")
	}
	t.Log("real PostgreSQL: parallel independent outcomes; accepted dependency unlock; persisted received/applied; actual handoff+missing return+verified new generation; no adoption; stale CAS and current-role denial")
}
