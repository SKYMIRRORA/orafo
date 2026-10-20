package harness

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"orafo/internal/gateway"
	"os"
	"path/filepath"
	"testing"
)

func TestPostgresFrozenBranchAdmissionAndLegacyBackfill(t *testing.T) {
	r := testRepository(t)
	ctx := context.Background()
	project, first, second, target := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	_, err := r.Pool.Exec(ctx, `CREATE TABLE projects(id uuid,workspace_id text,branch_id uuid,
status text NOT NULL DEFAULT 'active',paused_at timestamptz,pause_reason text NOT NULL DEFAULT '');
CREATE TABLE branches(id uuid,project_id uuid,workspace_id text);
CREATE TABLE creative_entities(id uuid,project_id uuid,workspace_id text,branch_id uuid)`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.Pool.Exec(ctx, `INSERT INTO projects(id,workspace_id,branch_id) VALUES($1,'workspace-test',$2)`, project, first); err != nil {
		t.Fatal(err)
	}
	if _, err = r.Pool.Exec(ctx, `INSERT INTO branches VALUES($1,$3,'workspace-test'),($2,$3,'workspace-test');`, first, second, project); err != nil {
		t.Fatal(err)
	}
	if _, err = r.Pool.Exec(ctx, `INSERT INTO creative_entities VALUES($1,$2,'workspace-test',$3)`, target, project, first); err != nil {
		t.Fatal(err)
	}
	run := Run{ID: uuid.NewString(), SessionID: uuid.NewString(), Scope: Scope{WorkspaceID: "workspace-test", ProjectID: project, ActorID: "actor-test", ObjectIDs: []string{target}, AllowGeneration: true}, Goal: "Explicit mock branch acceptance", Modality: "text", Budget: Budget{MaxSteps: 1, MaxOutputTokens: 64, MaxDurationSeconds: 60}}
	if err = r.Create(ctx, run); err != nil {
		t.Fatal(err)
	}
	// Simulate a legacy persisted Run, then the one-time migration. Its target's
	// physical branch wins even if the project default now points elsewhere.
	if _, err = r.Pool.Exec(ctx, `UPDATE projects SET branch_id=$1 WHERE id=$2`, second, project); err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile(filepath.Join("..", "..", "migrations", "009_runtime_branch.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.Pool.Exec(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	run, err = r.Get(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if run.Scope.BranchID != first {
		t.Fatalf("Run followed default instead of physical source branch: %s", run.Scope.BranchID)
	}
	resolved, err := r.ResolveBranch(ctx, "workspace-test", project, "")
	if err != nil || resolved != second {
		t.Fatalf("new default: %s %v", resolved, err)
	}
	if err = validateBranch(ctx, r.Pool, run.Scope, false); err != nil {
		t.Fatal(err)
	}
	firstRuns, err := r.ListBranch(ctx, "workspace-test", project, first)
	if err != nil || len(firstRuns) != 1 {
		t.Fatalf("first branch list: %d %v", len(firstRuns), err)
	}
	otherRuns, err := r.ListBranch(ctx, "workspace-test", project, second)
	if err != nil || len(otherRuns) != 0 {
		t.Fatalf("other branch list: %d %v", len(otherRuns), err)
	}
	if _, err = r.ResolveBranch(ctx, "another-workspace", project, first); err == nil {
		t.Fatal("cross-workspace branch was accepted")
	}
	// A moved/deleted target cannot reserve a paid request using a stale branch.
	if _, err = r.Pool.Exec(ctx, `UPDATE creative_entities SET branch_id=$1 WHERE id=$2`, second, target); err != nil {
		t.Fatal(err)
	}
	run, err = r.Transition(ctx, run.ID, Running, "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = r.PrepareAttempt(ctx, run, Attempt{OperationID: run.ID + "-step-0001", RunID: run.ID, Step: 1, Request: gateway.Request{Modality: "text", Count: 1, MaxOutputTokens: 64}})
	var runtimeErr *RuntimeError
	if !errors.As(err, &runtimeErr) || runtimeErr.Code != "TARGET_BRANCH_MISMATCH" {
		t.Fatalf("expected branch denial, got %v", err)
	}
	var reserved int
	if err = r.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_budget WHERE run_id=$1`, run.ID).Scan(&reserved); err != nil || reserved != 0 {
		t.Fatalf("unauthorized branch reserved budget: %d %v", reserved, err)
	}
}
