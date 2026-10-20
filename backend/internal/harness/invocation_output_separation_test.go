package harness

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// Storage routing must remain in the Run envelope, not in creative prose.
// This verifies the actual persisted provider request and human review gate.
func TestInvocationCandidateOutputSeparationPG(t *testing.T) {
	f, _, in := invocationPGFixture(t)
	ctx := context.Background()
	authorMarker := uuid.NewString()
	in.Goal += " 作者明确要求保留的作品编号：" + authorMarker
	preview, e := f.a.Repo.PreviewSkillInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	receipt, e := f.a.Repo.CreateSkillInvocation(ctx, f.scope, CreateSkillInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}, f.a.Gateway)
	if e != nil || receipt.State != "accepted" {
		t.Fatal(receipt, e)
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
	if len(run.Scope.ObjectIDs) != 1 || !strings.Contains(wire, authorMarker) {
		t.Fatal("routing or explicit author content lost")
	}
	if strings.Contains(wire, run.Scope.ObjectIDs[0]) || strings.Contains(wire, "候选保存目标") {
		t.Fatal("internal storage routing leaked into provider creative input")
	}
	if !strings.Contains(wire, "只输出作品候选正文") || !strings.Contains(wire, "不能声称已经冻结、审核通过或采用") {
		t.Fatal("candidate output boundary missing")
	}
	before := marshal(attempt)
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 0 || f.calls.Load() != 1 {
		t.Fatal("review gate changed", tick, e)
	}
	after, e := f.a.Repo.Attempt(ctx, run.ID+"-step-0001")
	if e != nil || !bytes.Equal(before, marshal(after)) {
		t.Fatal("persisted attempt changed", e)
	}
	writeSettingImageWire(t, "candidate-output-separated-attempt", attempt)
}

func TestInvocationCandidateOutputSeparationOrdinarySourceUnchanged(t *testing.T) {
	task := ProductionTask{Spec: ProductionTaskSpec{TargetObjectID: "target", RoleID: "script_editor", Recipe: "provider.text", Goal: "整理原稿"}, Frozen: ProductionFrozen{Title: "原始正文对象", Content: "作者确实选择的素材", ObjectRevision: 7}}
	run := productionChildRun(ProductionPlan{}, task)
	if !strings.Contains(run.Goal, "作者确实选择的素材") || !strings.Contains(run.Goal, "原始正文对象（版本 7）") {
		t.Fatal("ordinary production source changed", run.Goal)
	}
}
