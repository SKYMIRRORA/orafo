package harness

import (
	"context"
	"orafo/internal/domain"
	"testing"
)

func TestNarrationBuiltinRealSourceInstallationAndAdmission(t *testing.T) {
	f, in := narrationPGFixture(t)
	ctx := context.Background()
	s := builtinNarrationCaptionV1()
	page, e := f.a.Repo.MethodSourcePage(ctx, f.scope, s.ID, "")
	if e != nil || len(page.Versions) != 1 || page.Versions[0].Version != "1.0.0" {
		t.Fatal("builtin absent from real source", page, e)
	}
	id := domain.ID()
	added := methodApply(t, f, methodPreviewCommand(t, f, "install.add", id, methodRef(s)))
	in.InvocationID = domain.ID()
	in.SkillRef = methodRef(s)
	in.MethodSelection = MethodSelection{InstallID: id, ExpectedRevision: added.Revision, DependencyLockID: domain.ID()}
	if _, e = f.a.Repo.PreviewNarrationMethodInvocation(ctx, f.scope, in, f.a.Gateway); e == nil {
		t.Fatal("disabled installation previewed")
	}
	enabled := methodApply(t, f, methodPreviewCommand(t, f, "install.enable", id, methodRef(s)))
	in.MethodSelection = MethodSelection{InstallID: id, ExpectedRevision: enabled.Revision, DependencyLockID: enabled.DependencyLockID}
	preview, e := f.a.Repo.PreviewNarrationMethodInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	if preview.DependencyLock.Skill.DomainExecution.Narration.PackageSHA256 != s.DomainExecution.Narration.PackageSHA256 || preview.Plan.Input.Source.Manuscript.Text != in.Input.Source.Manuscript.Text {
		t.Fatal("real fixed definition or actual input lost")
	}
	receipt, e := f.a.Repo.CreateNarrationMethodInvocation(ctx, f.scope, CreateNarrationMethodInvocationV1{in, preview.PlanDigest}, f.a.Gateway)
	if e != nil || receipt.State != "accepted" {
		t.Fatal(receipt, e)
	}
	got, e := f.a.Repo.NarrationMethodAdmission(ctx, f.scope, in.InvocationID)
	if e != nil || got.CanonicalRequest != receipt.CanonicalRequest || got.RequestHash != receipt.RequestHash {
		t.Fatal("original proof differs", e)
	}
	if f.calls.Load() != 0 {
		t.Fatal("install/admission dispatched provider")
	}
}
