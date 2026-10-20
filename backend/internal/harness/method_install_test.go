package harness

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"orafo/internal/gateway"
	"strings"
	"sync"
	"testing"
)

func methodFixtureSkill(t *testing.T, f *promptFixture) Skill {
	t.Helper()
	var schema string
	if e := f.s.Pool.QueryRow(context.Background(), `SELECT current_schema()`).Scan(&schema); e != nil {
		t.Fatal(e)
	}
	t.Log("isolated PostgreSQL schema:", schema, "; provider is loopback httptest mock only")
	s := BuiltinSkills()[0]
	s.ID = "project.install-fixture"
	saved, e := f.a.Repo.SaveSkill(context.Background(), f.p.WorkspaceID, f.project.ID, f.p.UserID, s, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	return saved
}
func methodPreviewCommand(t *testing.T, f *promptFixture, kind, id, ref string) MethodInstallCommand {
	t.Helper()
	p, e := f.a.Repo.MethodInstallPreview(context.Background(), f.scope, kind, id, ref, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	if !p.Ready {
		t.Fatal(p.Blockers)
	}
	return MethodInstallCommand{ID: uuid.NewString(), ProjectID: f.project.ID, InstallID: id, Kind: kind, TargetRef: ref, ExpectedRevision: p.ExpectedRevision, PreviewDigest: p.Digest}
}
func methodApply(t *testing.T, f *promptFixture, c MethodInstallCommand) MethodInstallReceipt {
	t.Helper()
	r, e := f.a.Repo.ExecuteMethodInstall(context.Background(), f.scope, c, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func TestMethodInstallPGExplicitVersionCASReceiptsAndImmutableDependency(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	s := methodFixtureSkill(t, f)
	installs, e := f.a.Repo.MethodInstalls(ctx, f.scope, f.a.Gateway)
	if e != nil || len(installs) != 0 {
		t.Fatal("published methods were silently enabled", installs, e)
	}
	id := uuid.NewString()
	add := methodPreviewCommand(t, f, "install.add", id, methodRef(s))
	added := methodApply(t, f, add)
	if added.Status != "disabled" || added.Revision != 1 || added.DependencyLockID != "" {
		t.Fatal(added)
	}
	enable := methodPreviewCommand(t, f, "install.enable", id, methodRef(s))
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	receipts := make(chan MethodInstallReceipt, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, e := f.a.Repo.ExecuteMethodInstall(ctx, f.scope, enable, f.a.Gateway)
			receipts <- v
			errs <- e
		}()
	}
	wg.Wait()
	close(errs)
	close(receipts)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	lockID := ""
	for v := range receipts {
		if v.Status != "enabled" || v.Revision != 2 || v.DependencyLockID == "" {
			t.Fatal(v)
		}
		if lockID != "" && lockID != v.DependencyLockID {
			t.Fatal("same command created two locks")
		}
		lockID = v.DependencyLockID
	}
	var n int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_method_dependency_locks`).Scan(&n); e != nil || n != 1 {
		t.Fatal(n, e)
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE runtime_method_dependency_locks SET digest='tampered' WHERE id=$1`, lockID); e == nil {
		t.Fatal("immutable dependency lock overwritten")
	}
	if _, e = f.s.Pool.Exec(ctx, `DELETE FROM runtime_method_dependency_locks WHERE id=$1`, lockID); e == nil {
		t.Fatal("immutable dependency lock removed")
	}
	installs, e = f.a.Repo.MethodInstalls(ctx, f.scope, f.a.Gateway)
	if e != nil || !installs[0].Usable || installs[0].Install.SelectedVersion != s.Version {
		t.Fatal(installs, e)
	}
	newer := s
	newer.Version = "1.1.0"
	newer.Instructions += "\n明确提示未核对的信息。"
	newer, e = f.a.Repo.SaveSkill(ctx, f.p.WorkspaceID, f.project.ID, f.p.UserID, newer, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	change := methodPreviewCommand(t, f, "install.select_version", id, methodRef(newer))
	other := methodPreviewCommand(t, f, "install.disable", id, "")
	changed := methodApply(t, f, change)
	if changed.SelectedVersion != "1.1.0" || changed.DependencyLockID == lockID {
		t.Fatal(changed)
	}
	_, e = f.a.Repo.ExecuteMethodInstall(ctx, f.scope, other, f.a.Gateway)
	referenceErrorCode(t, e, "METHOD_REVISION_CONFLICT")
	reverted := methodApply(t, f, methodPreviewCommand(t, f, "install.select_version", id, methodRef(s)))
	if reverted.SelectedVersion != s.Version {
		t.Fatal(reverted)
	}
	removed := methodApply(t, f, methodPreviewCommand(t, f, "install.remove", id, ""))
	if removed.Status != "removed" {
		t.Fatal(removed)
	}
	restored := methodApply(t, f, methodPreviewCommand(t, f, "install.add", id, methodRef(s)))
	if restored.InstallID != id || restored.Status != "disabled" || restored.Revision != removed.Revision+1 {
		t.Fatal(restored)
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	original, e := f.a.Repo.MethodInstallReceipt(ctx, f.scope, enable.ID)
	if e != nil || original.DependencyLockID != lockID {
		t.Fatal(original, e)
	}
	p, e := f.a.Repo.MethodInstallPreview(ctx, f.scope, "install.enable", id, methodRef(s), f.a.Gateway)
	if e != nil || p.Writable || p.Ready {
		t.Fatal(p, e)
	}
	c := MethodInstallCommand{ID: uuid.NewString(), ProjectID: f.project.ID, InstallID: id, Kind: "install.enable", TargetRef: methodRef(s), ExpectedRevision: restored.Revision, PreviewDigest: p.Digest}
	_, e = f.a.Repo.ExecuteMethodInstall(ctx, f.scope, c, f.a.Gateway)
	referenceErrorCode(t, e, "AUTH_REVOKED")
	if f.calls.Load() != 0 {
		t.Fatal("install called provider")
	}
}
func TestMethodInstallPGDependenciesArchiveAndDuplicateSource(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	s := methodFixtureSkill(t, f)
	id := uuid.NewString()
	methodApply(t, f, methodPreviewCommand(t, f, "install.add", id, methodRef(s)))
	p, e := f.a.Repo.MethodInstallPreview(ctx, f.scope, "install.enable", id, methodRef(s), &gateway.Gateway{})
	if e != nil || p.Ready || len(p.Blockers) == 0 {
		t.Fatal("missing provider did not block enable", p, e)
	}
	enable := methodPreviewCommand(t, f, "install.enable", id, methodRef(s))
	changedGateway := *f.a.Gateway
	changedGateway.Text.Model = "different-configured-model"
	_, e = f.a.Repo.ExecuteMethodInstall(ctx, f.scope, enable, &changedGateway)
	referenceErrorCode(t, e, "METHOD_PREVIEW_CONFLICT")
	methodApply(t, f, enable)
	list, e := f.a.Repo.MethodInstalls(ctx, f.scope, &changedGateway)
	if e != nil || list[0].Usable || len(list[0].Blockers) == 0 {
		t.Fatal("configuration drift looked usable", list, e)
	}
	duplicate := methodPreviewCommand(t, f, "install.add", uuid.NewString(), methodRef(s))
	_, e = f.a.Repo.ExecuteMethodInstall(ctx, f.scope, duplicate, f.a.Gateway)
	referenceErrorCode(t, e, "METHOD_INSTALL_CONFLICT")
	before := methodPreviewCommand(t, f, "install.disable", id, "")
	archiveMethodFixture(t, f)
	_, e = f.a.Repo.ExecuteMethodInstall(ctx, f.scope, before, f.a.Gateway)
	referenceErrorCode(t, e, "PROJECT_ARCHIVED")
	original, e := f.a.Repo.MethodInstallReceipt(ctx, f.scope, enable.ID)
	if e != nil || original.Status != "enabled" {
		t.Fatal(original, e)
	}
	list, e = f.a.Repo.MethodInstalls(ctx, f.scope, f.a.Gateway)
	if e != nil || list[0].Usable {
		t.Fatal("archived method remained usable", e)
	}
	raw := string(marshal(p))
	if strings.Contains(raw, "mock-only") || strings.Contains(raw, "http://") {
		t.Fatal("preview leaked secret/endpoint")
	}
	if f.calls.Load() != 0 {
		t.Fatal("dependency check called provider")
	}
}
func TestMethodInstallPGPreviewDiffsAreActualAndNoPermissionGrant(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	s := methodFixtureSkill(t, f)
	id := uuid.NewString()
	methodApply(t, f, methodPreviewCommand(t, f, "install.add", id, methodRef(s)))
	methodApply(t, f, methodPreviewCommand(t, f, "install.enable", id, methodRef(s)))
	next := s
	next.Version = "1.1.0"
	next.Tools = []string{"memory.search"}
	next.Inputs = []Variable{{Name: "task.topic", Type: "text", Required: true}}
	next.Instructions += " {{task.topic}}"
	next.Examples = []MethodExample{{Name: "normal", Goal: "draft", Bindings: map[string]Binding{"task.topic": {Value: "topic"}}, ExpectValid: true}, {Name: "missing", Goal: "draft", Bindings: map[string]Binding{}, ExpectValid: false}}
	if _, e := f.a.Repo.SaveSkill(ctx, f.p.WorkspaceID, f.project.ID, f.p.UserID, next, f.a.Gateway); e != nil {
		t.Fatal(e)
	}
	p, e := f.a.Repo.MethodInstallPreview(ctx, f.scope, "install.select_version", id, methodRef(next), f.a.Gateway)
	if e != nil || !p.Ready {
		t.Fatal(p, e)
	}
	found := map[string]bool{}
	for _, d := range p.Differences {
		found[d.Kind] = true
	}
	for _, k := range []string{"input.added", "permissions.changed", "instructions.changed"} {
		if !found[k] {
			t.Fatal("actual source change omitted", k)
		}
	}
	var before, after []byte
	if e = f.s.Pool.QueryRow(ctx, `SELECT to_jsonb(m) FROM memberships m WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID).Scan(&before); e != nil {
		t.Fatal(e)
	}
	methodApply(t, f, methodPreviewCommand(t, f, "install.select_version", id, methodRef(next)))
	if e = f.s.Pool.QueryRow(ctx, `SELECT to_jsonb(m) FROM memberships m WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID).Scan(&after); e != nil {
		t.Fatal(e)
	}
	if string(before) != string(after) {
		t.Fatal("install granted membership")
	}
	var payload []byte
	if e = f.s.Pool.QueryRow(ctx, `SELECT payload FROM runtime_method_dependency_locks ORDER BY created_at DESC LIMIT 1`).Scan(&payload); e != nil {
		t.Fatal(e)
	}
	var lock MethodDependencyLock
	if e = json.Unmarshal(payload, &lock); e != nil {
		t.Fatal(e)
	}
	if lock.SkillRef != methodRef(next) || len(lock.Skill.Tools) != 1 || lock.Skill.Tools[0] != "memory.search" {
		t.Fatal(lock)
	}
}
