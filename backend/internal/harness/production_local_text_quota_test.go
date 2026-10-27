package harness

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func TestProductionLocalTextQuotaRejectsBeforeArtifactPublication(t *testing.T) {
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", "1")
	a, store, principal, project, create := productionFixture(t)
	a.Gateway = nil // This deterministic path must not call a model.
	originalSink := a.Sink
	var publicationErr error
	a.Sink = func(ctx context.Context, run Run, operation string, file gateway.Artifact) (string, error) {
		ref, err := originalSink(ctx, run, operation, file)
		publicationErr = err
		return ref, err
	}
	ctx := context.Background()
	target := create("complete deterministic local text exceeds one byte")
	scope := Scope{WorkspaceID: principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: principal.UserID, ObjectIDs: []string{target}}
	plan, err := a.Repo.CreateProduction(ctx, uuid.NewString(), scope, productionSpec(target))
	if err != nil {
		t.Fatal(err)
	}
	tick, err := a.ProductionReconcile(ctx, ProductionTickInput{PlanID: plan.ID})
	if err != nil || len(tick.Dispatch) != 1 {
		t.Fatalf("local dispatch: %+v %v", tick, err)
	}
	original := tick.Dispatch[0]
	if _, err = a.ProductionExecuteLocal(ctx, original); err != nil {
		t.Fatal(err)
	}
	var quota *domain.Error
	if !errors.As(publicationErr, &quota) || quota.Code != "storage_quota_exceeded" {
		t.Fatal("local sink did not reject with the typed quota error", publicationErr)
	}
	plan, err = a.Repo.Production(ctx, plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	usage, err := store.CapacityUsage(ctx, principal.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	var assets, takes int
	if err = store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM assets),(SELECT count(*) FROM takes)`).Scan(&assets, &takes); err != nil {
		t.Fatal(err)
	}
	if usage.StorageBytesEffective != 1 || usage.StorageUsedBytes != 0 || assets != 0 || takes != 0 || len(plan.Tasks) != 1 || plan.Tasks[0].RunID != original.RunID || plan.Tasks[0].Generation != original.Generation || plan.Tasks[0].State != "failed" || plan.Tasks[0].Reason != quota.Message || len(plan.Artifacts) != 1 || plan.Artifacts[0].ContractPassed || plan.Artifacts[0].Report["error"] != quota.Message {
		t.Fatal("local quota refusal published output or lost original failure identity", usage, assets, takes, plan)
	}
	if next, err := a.ProductionReconcile(ctx, ProductionTickInput{PlanID: plan.ID}); err != nil || len(next.Dispatch) != 0 {
		t.Fatal("failed original local output automatically redispatched", next, err)
	}
}

func TestProductionLocalTextFullQuotaReplayKeepsOriginalCandidate(t *testing.T) {
	a, store, principal, project, create := productionFixture(t)
	a.Gateway = nil
	ctx := context.Background()
	content := "exact full-quota local output"
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", strconv.Itoa(len(content)))
	target := create(content)
	scope := Scope{WorkspaceID: principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: principal.UserID, ObjectIDs: []string{target}}
	plan, err := a.Repo.CreateProduction(ctx, uuid.NewString(), scope, productionSpec(target))
	if err != nil {
		t.Fatal(err)
	}
	tick, err := a.ProductionReconcile(ctx, ProductionTickInput{PlanID: plan.ID})
	if err != nil || len(tick.Dispatch) != 1 {
		t.Fatalf("local dispatch: %+v %v", tick, err)
	}
	original := tick.Dispatch[0]
	for i := 0; i < 2; i++ {
		if _, err = a.ProductionExecuteLocal(ctx, original); err != nil {
			t.Fatal("original local output did not replay at full quota", err)
		}
	}
	plan, err = a.Repo.Production(ctx, plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	var assets, takes, selected int
	var actual string
	if err = store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM assets),(SELECT count(*) FROM takes),(SELECT count(*) FROM takes WHERE selected),(SELECT content FROM creative_entities WHERE id=$1)`, target).Scan(&assets, &takes, &selected, &actual); err != nil {
		t.Fatal(err)
	}
	usage, err := store.CapacityUsage(ctx, principal.WorkspaceID)
	if err != nil || usage.StorageUsedBytes != int64(len(content)) || assets != 1 || takes != 1 || selected != 0 || actual != content || len(plan.Artifacts) != 1 || !plan.Artifacts[0].ContractPassed || plan.Tasks[0].RunID != original.RunID || plan.Tasks[0].Generation != original.Generation || plan.Tasks[0].State != "delivered" {
		t.Fatal("replayed local output duplicated, adopted or changed its original candidate", usage, assets, takes, selected, actual, plan, err)
	}
}
