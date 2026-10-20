package harness

import (
	"context"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"os"
	"strings"
	"testing"
)

func TestBuiltinMethodsAndRequiredChecks(t *testing.T) {
	for _, skill := range BuiltinSkills() {
		v := ValidateMethod(skill, nil)
		if !v.Valid {
			t.Fatalf("builtin %s invalid: %+v", skill.ID, v)
		}
		if skill.DomainExecution != nil {
			skill.Outputs = []string{"missing-fixed-domain-output"}
		} else if skill.Execution != nil {
			skill.Checks = []string{"candidate_registered"}
		} else {
			skill.Steps = skill.Steps[:2]
		}
		if ValidateMethod(skill, nil).Valid {
			t.Fatal("missing output validation was accepted")
		}
	}
	skill := BuiltinSkills()[1]
	skill.Outputs = []string{"image_asset", "image_asset"}
	if ValidateMethod(skill, nil).Valid {
		t.Fatal("duplicate output hid missing candidate contract")
	}
}
func TestPostgresMethodVersionsAndRevocation(t *testing.T) {
	repo := testRepository(t)
	ctx := context.Background()
	run := testRun(t, repo)
	skill := BuiltinSkills()[0]
	skill.ID = "project.test-method"
	saved, e := repo.SaveSkill(ctx, "workspace-test", "project-test", "actor-test", skill, &gateway.Gateway{})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = repo.SaveSkill(ctx, "workspace-test", "project-test", "actor-test", skill, &gateway.Gateway{}); e == nil {
		t.Fatal("published method overwritten")
	}
	if _, e = repo.Skill(ctx, "workspace-test", "another-project", saved.ID+"@"+saved.Version); e == nil {
		t.Fatal("cross-project skill leaked")
	}
	if _, e = repo.Pool.Exec(ctx, `UPDATE runtime_skill_versions SET status='revoked' WHERE id=$1`, saved.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = repo.Skill(ctx, "workspace-test", "project-test", saved.ID+"@"+saved.Version); e == nil {
		t.Fatal("revoked method admitted")
	}
	run.SkillRef = saved.ID + "@" + saved.Version
	if _, e = repo.Pool.Exec(ctx, `UPDATE runtime_runs SET data=$2 WHERE id=$1`, run.ID, marshal(run)); e != nil {
		t.Fatal(e)
	}
	run, e = repo.Transition(ctx, run.ID, Running, "")
	if e != nil {
		t.Fatal(e)
	}
	attempt := Attempt{OperationID: run.ID + "-step-0001", RunID: run.ID, Step: 1, Request: gateway.Request{Modality: "text", Count: 1, MaxOutputTokens: 100}}
	if owned, e := repo.PrepareAttempt(ctx, run, attempt); e == nil || owned || !strings.Contains(e.Error(), "SKILL_NOT_PUBLISHED") {
		t.Fatalf("method revocation between compilation and final admission was ignored: %v", e)
	}
}
func TestPostgresMemoryForgetPurgesCompilerAndSpool(t *testing.T) {
	aFixture, _, principal, project, create := productionFixture(t)
	repo := aFixture.Repo
	ctx := context.Background()
	run := Run{ID: domain.ID(), SessionID: domain.ID(), Scope: Scope{WorkspaceID: principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: principal.UserID, ObjectIDs: []string{create("target")}, AllowGeneration: true}, Goal: "tone", Modality: "text", Budget: Budget{MaxSteps: 3, MaxOutputTokens: 100, MaxDurationSeconds: 300}}
	if e := repo.Create(ctx, run); e != nil {
		t.Fatal(e)
	}
	run, _ = repo.Transition(ctx, run.ID, Running, "")
	memory, e := repo.CreateMemory(ctx, MemoryEntry{WorkspaceID: run.Scope.WorkspaceID, ProjectID: run.Scope.ProjectID, ActorID: run.Scope.ActorID, Kind: "preference", Predicate: "tone", Value: "PRIVATE_TEST_VALUE", Source: "test", Status: "confirmed"})
	if e != nil {
		t.Fatal(e)
	}
	render, e := Compile(PromptDefinition{}, run.Goal, []MemoryEntry{memory}, 1000)
	if e != nil {
		t.Fatal(e)
	}
	_, pin, e := repo.RetrieveStepMemories(ctx, run, 1)
	if e != nil {
		t.Fatal(e)
	}
	BindMemoryRetrieval(&render, pin)
	attempt := Attempt{OperationID: run.ID + "-step-0001", RunID: run.ID, Step: 1, Request: gateway.Request{Modality: "text", Count: 1, MaxOutputTokens: 100, Messages: render.Messages}, Render: render}
	if owned, e := repo.PrepareAttempt(ctx, run, attempt); e != nil || !owned {
		t.Fatal(e)
	}
	a := Activities{Repo: repo, SpoolRoot: t.TempDir()}
	if e = a.saveSpool(attempt.OperationID, gateway.Result{Text: "PRIVATE_TEST_VALUE"}); e != nil {
		t.Fatal(e)
	}
	if e = repo.UpdateMemory(ctx, run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.ActorID, memory.ID, memory.Revision, "deleted", ""); e != nil {
		t.Fatal(e)
	}
	if e = a.PurgeOnce(ctx); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(a.spoolPath(attempt.OperationID)); !os.IsNotExist(e) {
		t.Fatal("private spool remains", e)
	}
	stored, e := repo.Attempt(ctx, attempt.OperationID)
	if e != nil {
		t.Fatal(e)
	}
	if strings.Contains(string(marshal(stored)), "PRIVATE_TEST_VALUE") {
		t.Fatal("deleted memory remains in compiled request")
	}
	memories, e := repo.Memories(ctx, run.Scope.WorkspaceID, run.Scope.ProjectID, true)
	if e != nil || len(memories) != 0 {
		t.Fatal("deleted memory still retrieved")
	}
}
