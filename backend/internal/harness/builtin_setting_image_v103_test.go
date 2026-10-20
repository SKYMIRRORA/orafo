package harness

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/gateway"
)

func TestBuiltinSettingImageV103SourceLimitsAndLegacyVersions(t *testing.T) {
	for ref, want := range map[string]string{
		"orafo.setting-image-sample@1.0.0": "c60d7f36a1b124c952ceb3ea92566666d0ca61a91cf2460dd732c21b6524bac1",
		"orafo.setting-image-sample@1.0.1": "5035347e80f35db0ad1c5038d2608d720c5d761b0fdd781b455bd9af3dc18e66",
		"orafo.setting-image-sample@1.0.2": "8dc49239a5243ab342ba868be1dd660da4d47df4812a215d361568d1a9910f98",
	} {
		old, e := ResolveSkill(ref)
		if e != nil || methodSkillHash(old) != want {
			t.Fatal("published version changed", ref, e)
		}
	}
	s, e := ResolveSkill("orafo.setting-image-sample@1.0.3")
	if e != nil {
		t.Fatal(e)
	}
	_, in := settingImageRequest(t)
	in.SkillRef = methodRef(s)
	in.Budget.MaxOutputTokens = 5096
	source := "雨刚停的森林。灰绿色旧茶壶邮局，圆门，深靛蓝围巾的小刺猬。正文可少于300字，不扩写故事、材料、构造或尺寸。"
	in.Bindings["sourceText"] = Binding{Value: source, Source: "user"}
	in.Bindings["detail"] = Binding{Value: float64(0), Unit: "级", Source: "user"}
	in.Bindings["plain"] = Binding{Value: false, Source: "user"}
	before := marshal(in)
	v, e := CompileSkillInvocation(s, in)
	if e != nil {
		t.Fatal(e)
	}
	text := v.Spec.Tasks[0].Goal
	if !strings.Contains(text, source) || strings.Contains(text, "300—500") || !strings.Contains(text, "无最低字数") || !strings.Contains(text, "细节程度：0 级") || !strings.Contains(text, "保留朴素日常感：false") {
		t.Fatal("author limits/default contradiction", text)
	}
	if !bytes.Equal(before, marshal(in)) || len(s.Tools) != 0 || len(s.Execution.Stages) != 2 || !s.Execution.Stages[0].RequiresReview || !s.Execution.Stages[1].RequiresReview {
		t.Fatal("request, authority or human gates changed")
	}
	old, _ := ResolveSkill("orafo.setting-image-sample@1.0.2")
	if !bytes.Equal(marshal(s.Execution.Stages[1]), marshal(old.Execution.Stages[1])) || !bytes.Equal(marshal(s.Execution.Stages[0].Budget), marshal(old.Execution.Stages[0].Budget)) || v.Spec.Tasks[1].Size != "1536x864" || strings.Contains(v.Spec.Tasks[1].Goal, source) {
		t.Fatal("image handoff or budget changed")
	}
	writeSettingImageWire(t, "v103-compiled-author-limits", v)
}

func TestBuiltinSettingImageV103PGExplicitSelectionAndReviewGate(t *testing.T) {
	f, _, base := invocationPGFixture(t)
	f.a.Gateway.Image = gateway.Channel{Endpoint: f.a.Gateway.Text.Endpoint, Model: "image-01", APIKey: "synthetic-only", AllowHTTP: true}
	f.a.Gateway.ImageProtocol = "minimax"
	ctx := context.Background()
	old, in := settingImageRequest(t)
	old, _ = ResolveSkill("orafo.setting-image-sample@1.0.2")
	next, e := ResolveSkill("orafo.setting-image-sample@1.0.3")
	if e != nil {
		t.Fatal(e)
	}
	id := uuid.NewString()
	methodApply(t, f, methodPreviewCommand(t, f, "install.add", id, methodRef(old)))
	lock := methodApply(t, f, methodPreviewCommand(t, f, "install.enable", id, methodRef(old)))
	in.BranchID = base.BranchID
	in.Targets = base.Targets
	in.SkillRef = methodRef(old)
	in.Budget.MaxOutputTokens = 5096
	in.MethodSelection = MethodSelection{InstallID: id, ExpectedRevision: lock.Revision, DependencyLockID: lock.DependencyLockID}
	preview, e := f.a.Repo.PreviewSkillInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	oldReceipt, e := f.a.Repo.CreateSkillInvocation(ctx, f.scope, CreateSkillInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}, f.a.Gateway)
	if e != nil || oldReceipt.State != "accepted" {
		t.Fatal(oldReceipt, e)
	}
	selected := methodApply(t, f, methodPreviewCommand(t, f, "install.select_version", id, methodRef(next)))
	oldAgain, e := f.a.Repo.SkillInvocationAdmission(ctx, f.scope, in.InvocationID)
	if e != nil || !bytes.Equal(marshal(oldReceipt), marshal(oldAgain)) {
		t.Fatal("old admission changed", e)
	}
	in.InvocationID = uuid.NewString()
	in.SkillRef = methodRef(next)
	in.MethodSelection = MethodSelection{InstallID: id, ExpectedRevision: selected.Revision, DependencyLockID: selected.DependencyLockID}
	preview, e = f.a.Repo.PreviewSkillInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	admitted, e := f.a.Repo.CreateSkillInvocation(ctx, f.scope, CreateSkillInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}, f.a.Gateway)
	if e != nil || admitted.State != "accepted" || f.calls.Load() != 0 {
		t.Fatal(admitted, e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	if got := invocationExecute(t, f, tick.Dispatch[0]); got.Outcome != "completed" {
		t.Fatal(got)
	}
	run, e := f.a.Repo.Get(ctx, tick.Dispatch[0].RunID)
	if e != nil {
		t.Fatal(e)
	}
	attempt, e := f.a.Repo.Attempt(ctx, run.ID+"-step-0001")
	if e != nil {
		t.Fatal(e)
	}
	wire := string(marshal(attempt.Request))
	if strings.Contains(wire, "300—500") || !strings.Contains(wire, "无最低字数") || !strings.Contains(wire, "雨后小书店") {
		t.Fatal("actual request ignored new instruction", wire)
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 0 || f.calls.Load() != 1 {
		t.Fatal("image dispatched before human accepted text", tick, e)
	}
	writeSettingImageWire(t, "v103-original-admission", admitted)
	writeSettingImageWire(t, "v103-actual-text-attempt", attempt)
}
