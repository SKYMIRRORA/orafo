package harness

import (
	"context"
	"orafo/internal/domain"
	"reflect"
	"testing"
)

func storyGroupAction(t *testing.T, f *promptFixture, id string, index int) StoryMethodGroupActionV1 {
	t.Helper()
	v, e := f.a.Repo.StoryMethodInvocation(context.Background(), f.scope, id)
	if e != nil {
		t.Fatal(e)
	}
	g := v.Groups[index]
	return StoryMethodGroupActionV1{SchemaVersion: 1, InvocationID: id, MessageID: domain.ID(), BranchID: f.scope.BranchID, GroupID: g.ID, ExpectedInvocationRevision: v.Revision, ExpectedGroupRevision: g.Revision, SourceDigest: v.SourceDigest}
}
func verifyStorySampleChoice(t *testing.T, f *promptFixture, id string) {
	t.Helper()
	ctx := context.Background()
	before, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, id)
	if e != nil {
		t.Fatal(e)
	}
	action := storyGroupAction(t, f, id, 2)
	missing, e := f.svc.CheckStoryMethodGroup(ctx, f.scope, action, false)
	if e != nil || missing.Ready || len(missing.Blockers) == 0 {
		t.Fatal("empty sample passed", missing, e)
	}
	if _, e = f.svc.ApplyStoryMethodGroup(ctx, f.scope, StoryMethodGroupRequestV1{Action: action, Kind: "accept-group", CheckerDigest: missing.Digest, Reason: "空样片不能直接接收"}); e == nil {
		t.Fatal("empty sample accepted")
	}
	request := StoryMethodGroupRequestV1{Action: action, Kind: "select-sample", Shot: &domain.FilmEntityRefV1{EntityID: domain.ID(), Revision: 1}, Reason: "明确从实际剧本选择样片镜头"}
	if _, e = f.svc.ApplyStoryMethodGroup(ctx, f.scope, request); e == nil {
		t.Fatal("foreign/nonexistent shot chosen")
	}
	request.Shot = &domain.FilmEntityRefV1{EntityID: before.Source.OrderedShots[0].Entity.ID, Revision: before.Source.OrderedShots[0].Entity.Revision}
	receipt, e := f.svc.ApplyStoryMethodGroup(ctx, f.scope, request)
	if e != nil || receipt.State != "applied" || receipt.ItemID == "" {
		t.Fatal(receipt, e)
	}
	for i := 0; i < 2; i++ {
		read, e := f.a.Repo.StoryMethodGroupReceipt(ctx, f.scope, id, action.MessageID)
		if e != nil || !reflect.DeepEqual(read, receipt) {
			t.Fatal("sample GET not exact", e)
		}
	}
	replay, e := f.svc.ApplyStoryMethodGroup(ctx, f.scope, request)
	if e != nil || !reflect.DeepEqual(replay, receipt) {
		t.Fatal("sample duplicate changed", e)
	}
	after, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, id)
	if e != nil || len(after.Groups[2].Items) != 1 || after.Groups[2].Items[0].ID != receipt.ItemID || after.Groups[2].Items[0].RunID != nil || after.Groups[2].Items[0].EntityID == nil || *after.Groups[2].Items[0].EntityID != request.Shot.EntityID || after.SourceDigest != before.SourceDigest || !reflect.DeepEqual(after.Groups[0:2], before.Groups[0:2]) {
		t.Fatal("sample created fake run or modified confirmed upstream", e)
	}
	request.Action = storyGroupAction(t, f, id, 2)
	if _, e = f.svc.ApplyStoryMethodGroup(ctx, f.scope, request); e == nil {
		t.Fatal("new request silently replaced existing sample")
	}
}
func TestStoryMethodPGNoSubjectsRequiresExplicitReviewAndActualSample(t *testing.T) {
	f, in := storyMethodAcceptedFixture(t)
	ctx := context.Background()
	v, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	requirement, proposal := domain.ID(), domain.ID()
	ops := []domain.StoryMethodStructureOperationV1{{Kind: "requirement-upsert", Requirement: &domain.StoryMethodRequirementV1{ID: requirement, Text: "保留原稿举伞动作", BlockID: v.Source.Document.Blocks[1].ID, Start: 0, End: 2, Disposition: "active"}}, {Kind: "shot-propose", Propose: &domain.StoryMethodShotProposeV1{ID: proposal, RequirementID: requirement, Title: "举伞", Description: "依原文保留动作", DurationSeconds: 4}}, {Kind: "shot-apply", Apply: &domain.StoryMethodShotApplyV1{ProposalID: proposal, Confirmed: true}}}
	for _, op := range ops {
		request := storyStepRequest(t, f, in.InvocationID, op)
		plan, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, request)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: plan}); e != nil {
			t.Fatal(e)
		}
	}
	action := storyStepRequest(t, f, in.InvocationID, ops[0]).Action
	check, e := f.s.CheckStoryMethodStructure(ctx, f.p, f.project.ID, action)
	if e != nil || !check.Ready {
		t.Fatal(check, e)
	}
	if _, e = f.s.AcceptStoryMethodStructure(ctx, f.p, f.project.ID, domain.StoryMethodStageReviewV1{Action: action, CheckerDigest: check.Digest, Reason: "已明确无独立人物场景对象的原稿与实际镜头映射"}); e != nil {
		t.Fatal(e)
	}
	group := storyGroupAction(t, f, in.InvocationID, 1)
	empty, e := f.svc.CheckStoryMethodGroup(ctx, f.scope, group, false)
	if e != nil || empty.Ready {
		t.Fatal("empty direction implicit success", empty, e)
	}
	explicit, e := f.svc.CheckStoryMethodGroup(ctx, f.scope, group, true)
	if e != nil || !explicit.Ready || len(explicit.Proofs) != 0 {
		t.Fatal(explicit, e)
	}
	request := StoryMethodGroupRequestV1{Action: group, Kind: "accept-group", NoSubjects: true, CheckerDigest: explicit.Digest, Reason: "本片原稿没有独立角色或场景资产，明确按镜头制作而非伪造方向图"}
	receipt, e := f.svc.ApplyStoryMethodGroup(ctx, f.scope, request)
	if e != nil || receipt.Check == nil || !receipt.Check.NoSubjects {
		t.Fatal(receipt, e)
	}
	read, e := f.a.Repo.StoryMethodGroupReceipt(ctx, f.scope, in.InvocationID, group.MessageID)
	if e != nil || !reflect.DeepEqual(read, receipt) {
		t.Fatal("group GET mismatch", e)
	}
	verifyStorySampleChoice(t, f, in.InvocationID)
	if f.calls.Load() != 0 {
		t.Fatal("no-subject review called provider")
	}
}
