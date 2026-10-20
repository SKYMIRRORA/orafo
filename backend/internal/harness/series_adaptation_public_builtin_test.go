package harness

import (
	"context"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"testing"
)

func TestSeriesPublicBuiltinDefinitionAndUnavailableCapabilities(t *testing.T) {
	skill, e := ResolveSkill("orafo.series-adaptation@1.0.0")
	if e != nil {
		t.Fatal(e)
	}
	n := 0
	for _, s := range BuiltinSkills() {
		if methodRef(s) == methodRef(skill) {
			n++
		}
	}
	if n != 1 {
		t.Fatal("duplicate public version")
	}
	if skill.Verification != "adapter_implemented_live_unverified" {
		t.Fatal("publication misstates live quality")
	}
	// Definition validity and deployed dependencies are separate. Missing
	// adapters are explicit blockers at installation and original admission.
	definition := ValidateMethod(skill, nil)
	if !definition.Valid || len(definition.MissingCapabilities) != 3 {
		t.Fatal(definition)
	}
	caps := []gateway.Capability{{ID: "text.generate"}, {ID: "audio.tts"}, {ID: "audio.asr"}}
	unavailable := ValidateMethod(skill, caps)
	if !unavailable.Valid || len(unavailable.MissingCapabilities) != 3 {
		t.Fatal("unavailable IDs counted as real capability", unavailable)
	}
	for i := range caps {
		caps[i].Available = true
	}
	available := ValidateMethod(skill, caps)
	if !available.Valid || len(available.MissingCapabilities) != 0 {
		t.Fatal(available)
	}
	skill.Outputs = []string{"image_asset"}
	if ValidateMethod(skill, caps).Valid {
		t.Fatal("generic output replaced complete method")
	}
}

func TestSeriesPublicBuiltinPGMissingAdaptersBlockEnableAndOriginalAdmission(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	skill, e := ResolveSkill("orafo.series-adaptation@1.0.0")
	if e != nil {
		t.Fatal(e)
	}
	id := domain.ID()
	add := methodPreviewCommand(t, f, "install.add", id, methodRef(skill))
	receipt := methodApply(t, f, add)
	if receipt.Status != "disabled" || receipt.DependencyLockID != "" {
		t.Fatal("missing adapters enabled method", receipt)
	}
	p, e := f.a.Repo.MethodInstallPreview(ctx, f.scope, "install.enable", id, methodRef(skill), f.a.Gateway)
	if e != nil || p.Ready || len(p.Blockers) == 0 {
		t.Fatal("missing adapters not explained", p, e)
	}
	in := MethodInstallCommand{ID: domain.ID(), ProjectID: f.project.ID, InstallID: id, Kind: "install.enable", TargetRef: methodRef(skill), ExpectedRevision: p.ExpectedRevision, PreviewDigest: p.Digest}
	if _, e = f.a.Repo.ExecuteMethodInstall(ctx, f.scope, in, f.a.Gateway); e == nil {
		t.Fatal("disabled capabilities bypassed original enable")
	}
	got, e := f.a.Repo.MethodInstallReceipt(ctx, f.scope, add.ID)
	if e != nil || got.ID != receipt.ID || got.Status != "disabled" {
		t.Fatal("original disabled receipt changed", e)
	}
	var locks, admissions int
	if e = f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_method_dependency_locks),(SELECT count(*) FROM series_adaptation_invocations)`).Scan(&locks, &admissions); e != nil || locks != 0 || admissions != 0 || f.calls.Load() != 0 {
		t.Fatal("missing adapters created original work", locks, admissions, e)
	}
	seriesSpeechWire(t, "missing-capability-preview", p)
	seriesSpeechWire(t, "disabled-original-install", got)
}
