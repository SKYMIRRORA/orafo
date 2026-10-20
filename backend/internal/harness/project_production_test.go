package harness

import (
	"context"
	"github.com/google/uuid"
	"orafo/internal/gateway"
	"strings"
	"testing"
)

func TestProjectPauseBlocksNewProductionAndPreservesStartedOutput(t *testing.T) {
	a, s, p, project, create := productionFixture(t)
	ctx := context.Background()
	one, two := create("已经开始的本地文稿"), create("尚未开始的文稿")
	scope := Scope{WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: p.UserID, ObjectIDs: []string{one, two}}
	spec := productionSpec(one, two)
	plan, e := a.Repo.CreateProduction(ctx, uuid.NewString(), scope, spec)
	if e != nil {
		t.Fatal(e)
	}
	tick, e := a.ProductionReconcile(ctx, ProductionTickInput{PlanID: plan.ID})
	if e != nil || len(tick.Dispatch) != 2 {
		t.Fatalf("dispatch: %+v %v", tick, e)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	base := a.Sink
	a.Sink = func(c context.Context, r Run, op string, f gateway.Artifact) (string, error) {
		close(entered)
		<-release
		return base(c, r, op, f)
	}
	done := make(chan error, 1)
	go func() { _, e := a.ProductionExecuteLocal(ctx, tick.Dispatch[0]); done <- e }()
	<-entered
	if _, e = s.Pool.Exec(ctx, `UPDATE projects SET paused_at=now(),paused_by=$2,pause_reason='pause fixture' WHERE id=$1`, project.ID, p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = a.Repo.CreateProduction(ctx, uuid.NewString(), scope, spec); e == nil || !strings.Contains(e.Error(), "PROJECT_PRODUCTION_PAUSED") {
		t.Fatalf("paused creation: %v", e)
	}
	// Idempotent read of an already-created plan remains a read.
	if old, e := a.Repo.CreateProduction(ctx, plan.ID, scope, spec); e != nil || old.ID != plan.ID {
		t.Fatalf("creation receipt lost: %v", e)
	}
	close(release)
	if e = <-done; e != nil {
		t.Fatal(e)
	}
	if _, e = a.ProductionExecuteLocal(ctx, tick.Dispatch[1]); e != nil {
		t.Fatal(e)
	}
	plan, e = a.Repo.Production(ctx, plan.ID)
	if e != nil {
		t.Fatal(e)
	}
	good, blocked := 0, 0
	for _, v := range plan.Artifacts {
		if v.ContractPassed && len(v.Refs) > 0 {
			good++
		}
		message, _ := v.Report["error"].(string)
		if strings.Contains(message, "PROJECT_PRODUCTION_PAUSED") {
			blocked++
		}
	}
	if good != 1 || blocked != 1 {
		t.Fatalf("already started output was lost or new paused task ran: %+v", plan.Artifacts)
	}
}
