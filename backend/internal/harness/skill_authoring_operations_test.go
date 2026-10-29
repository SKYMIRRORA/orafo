package harness

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"orafo/internal/domain"
	"testing"
)

func authorOperationFixture(t *testing.T, f *promptFixture, skill Skill) SkillAuthoringOperation {
	t.Helper()
	skill.ID = "project.author-" + uuid.NewString()
	skill.Status = "published"
	return SkillAuthoringOperation{SchemaVersion: 1, OperationID: uuid.NewString(), WorkspaceID: f.scope.WorkspaceID, ProjectID: f.scope.ProjectID, ActorID: f.scope.ActorID, Kind: "version.save", Save: &SkillAuthoringSave{ExpectedAbsent: true, Skill: skill}}
}
func applyAuthorOperation(t *testing.T, f *promptFixture, scope Scope, c SkillAuthoringOperation) SkillAuthoringReceipt {
	t.Helper()
	p, e := f.a.Repo.PreviewSkillAuthoringOperation(context.Background(), scope, c, f.a.Gateway)
	if e != nil || !p.Ready {
		t.Fatal(p, e)
	}
	c.PreviewDigest = p.Digest
	r, e := f.a.Repo.ExecuteSkillAuthoringOperation(context.Background(), scope, c, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	if r.RequestHash != imageHash([]byte(r.CanonicalRequest)) || r.Request.OperationID != c.OperationID {
		t.Fatal("full original author request missing", r)
	}
	return r
}

func TestSkillAuthoringPGOriginalVersionPortableCopyAndStatusCAS(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	c := authorOperationFixture(t, f, BuiltinSkills()[0])
	saved := applyAuthorOperation(t, f, f.scope, c)
	read, e := f.a.Repo.SkillAuthoringOperationReceipt(ctx, f.scope, c.OperationID)
	if e != nil || read.RequestHash != saved.RequestHash || read.Result.Version.DefinitionSHA256 != saved.Result.Version.DefinitionSHA256 {
		t.Fatal(read, e)
	}
	replay, e := f.a.Repo.ExecuteSkillAuthoringOperation(ctx, f.scope, saved.Request, f.a.Gateway)
	if e != nil || replay.CanonicalRequest != saved.CanonicalRequest {
		t.Fatal(replay, e)
	}
	other, e := f.s.CreateProject(ctx, f.p, "明确复用方法目标工程", "narrative", "")
	if e != nil {
		t.Fatal(e)
	}
	scope := f.scope
	scope.ProjectID = other.ID
	scope.BranchID = other.BranchID
	original, e := f.a.Repo.SkillAuthoringSource(ctx, scope, "project", f.project.ID, c.Save.Skill.ID, c.Save.Skill.Version)
	if e != nil {
		t.Fatal(e)
	}
	copyC := SkillAuthoringOperation{SchemaVersion: 1, OperationID: uuid.NewString(), WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, ActorID: scope.ActorID, Kind: "version.copy", Copy: &SkillAuthoringCopy{Source: original.Pin, ID: "project.copy-" + uuid.NewString(), Version: "1.0.0", Status: "draft", ExpectedAbsent: true}}
	copied := applyAuthorOperation(t, f, scope, copyC)
	if copied.Result.Source == nil || *copied.Result.Source != original.Pin || copied.Result.Version.ID == original.Pin.ID || copied.Result.Version.Status != "draft" {
		t.Fatal(copied)
	}
	var installs, runs int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_skill_installs`).Scan(&installs); e != nil || installs != 0 {
		t.Fatal(installs, e)
	}
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs`).Scan(&runs); e != nil || runs != 0 {
		t.Fatal(runs, e)
	}
	statusC := SkillAuthoringOperation{SchemaVersion: 1, OperationID: uuid.NewString(), WorkspaceID: f.scope.WorkspaceID, ProjectID: f.scope.ProjectID, ActorID: f.scope.ActorID, Kind: "version.status", Status: &SkillAuthoringStatus{ID: c.Save.Skill.ID, Version: c.Save.Skill.Version, ExpectedStatus: "published", ExpectedDefinitionSHA256: saved.Result.Version.DefinitionSHA256, Status: "deprecated"}}
	applyAuthorOperation(t, f, f.scope, statusC)
	stale := statusC
	stale.OperationID = uuid.NewString()
	stale.Status = &SkillAuthoringStatus{ID: statusC.Status.ID, Version: statusC.Status.Version, ExpectedStatus: "published", ExpectedDefinitionSHA256: statusC.Status.ExpectedDefinitionSHA256, Status: "revoked"}
	if _, e = f.a.Repo.PreviewSkillAuthoringOperation(ctx, f.scope, stale, f.a.Gateway); e == nil {
		t.Fatal("stale expected status accepted")
	}
	read, e = f.a.Repo.SkillAuthoringOperationReceipt(ctx, f.scope, c.OperationID)
	if e != nil || read.Result.Version.Status != "published" {
		t.Fatal("historical published receipt lost after legitimate later status", read, e)
	}
	stale.Copy = &SkillAuthoringCopy{}
	if stale.Validate(false) == nil {
		t.Fatal("multiple author variants")
	}
	tampered := saved.Result
	tampered.Version.DefinitionSHA256 = domain.ScriptHash("forged target definition")
	if _, e = f.s.Pool.Exec(ctx, `UPDATE runtime_skill_authoring_operations SET result=$2 WHERE id=$1`, c.OperationID, marshal(tampered)); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.SkillAuthoringOperationReceipt(ctx, f.scope, c.OperationID); e == nil {
		t.Fatal("tampered result hash trusted")
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE runtime_skill_authoring_operations SET result=$2 WHERE id=$1`, c.OperationID, marshal(saved.Result)); e != nil {
		t.Fatal(e)
	}
	wrong := f.scope
	wrong.ActorID = uuid.NewString()
	if _, e = f.a.Repo.SkillAuthoringOperationReceipt(ctx, wrong, c.OperationID); e == nil {
		t.Fatal("another actor recovered original author receipt")
	}
	if f.calls.Load() != 0 {
		t.Fatal("authoring invoked model", f.calls.Load())
	}
}
func TestSkillAuthoringPGRejectsNonportableCopyForeignIdentityAndRevokedSources(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	c := authorOperationFixture(t, f, BuiltinSkills()[0])
	saved := applyAuthorOperation(t, f, f.scope, c)
	other, e := f.s.CreateProject(ctx, f.p, "方法目标", "narrative", "")
	if e != nil {
		t.Fatal(e)
	}
	scope := f.scope
	scope.ProjectID = other.ID
	scope.BranchID = other.BranchID
	hijack := c
	hijack.OperationID = uuid.NewString()
	hijack.ProjectID = other.ID
	skill := c.Save.Skill
	skill.Version = "9.0.0"
	hijack.Save = &SkillAuthoringSave{ExpectedAbsent: true, Skill: skill}
	if _, e = f.a.Repo.PreviewSkillAuthoringOperation(ctx, scope, hijack, f.a.Gateway); e == nil {
		t.Fatal("foreign method ID lineage hijacked")
	}
	var nonportable Skill
	found := false
	for _, s := range BuiltinSkills() {
		if s.DomainExecution != nil || s.Execution != nil {
			nonportable = s
			found = true
			break
		}
	}
	if !found {
		t.Fatal("registered nonportable domain fixture absent")
	}
	source, e := f.a.Repo.SkillAuthoringSource(ctx, scope, "builtin", "", nonportable.ID, nonportable.Version)
	if e != nil {
		t.Fatal(e)
	}
	copyC := SkillAuthoringOperation{SchemaVersion: 1, OperationID: uuid.NewString(), WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, ActorID: scope.ActorID, Kind: "version.copy", Copy: &SkillAuthoringCopy{Source: source.Pin, ID: "project.nonportable-" + uuid.NewString(), Version: "1.0.0", Status: "draft", ExpectedAbsent: true}}
	if _, e = f.a.Repo.PreviewSkillAuthoringOperation(ctx, scope, copyC, f.a.Gateway); e == nil {
		t.Fatal("domain reference silently stripped for copy")
	}
	s, e := f.a.Repo.SkillAuthoringSource(ctx, scope, "project", f.project.ID, c.Save.Skill.ID, c.Save.Skill.Version)
	if e != nil {
		t.Fatal(e)
	}
	copyC.Copy.Source = s.Pin
	copyC.Copy.ID = "project.revoked-copy-" + uuid.NewString()
	if _, e = f.s.Pool.Exec(ctx, `UPDATE runtime_skill_versions SET status='revoked' WHERE id=$1 AND version=$2`, s.Pin.ID, s.Pin.Version); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.PreviewSkillAuthoringOperation(ctx, scope, copyC, f.a.Gateway); e == nil {
		t.Fatal("revoked source copied using stale pin")
	}
	raw, _ := json.Marshal(saved.Request)
	if len(raw) == 0 {
		t.Fatal("original full request absent")
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.SkillAuthoringOperationReceipt(ctx, f.scope, c.OperationID); e == nil {
		t.Fatal("revoked author could read original receipt")
	}
}
