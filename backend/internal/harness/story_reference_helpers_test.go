package harness

import (
	"context"
	"orafo/internal/domain"
	"testing"
)

func storyReferenceFixture(t *testing.T, kind string, configure ...func(*promptFixture)) (*promptFixture, StoryMethodInvocationRequestV1, StoryMethodMediaRequestV1) {
	t.Helper()
	ctx := context.Background()
	f, in := storyMethodPGFixture(t)
	in.Input.Sound = "silent"
	in.Input.Visual = "still"
	if len(configure) > 0 {
		methodApply(t, f, methodPreviewCommand(t, f, "install.disable", in.MethodSelection.InstallID, ""))
		for _, change := range configure {
			change(f)
		}
		enabled := methodApply(t, f, methodPreviewCommand(t, f, "install.enable", in.MethodSelection.InstallID, in.SkillRef))
		in.MethodSelection.ExpectedRevision = enabled.Revision
		in.MethodSelection.DependencyLockID = enabled.DependencyLockID
	}
	installed := methodEnabled(t, f, builtinStoryShortV025())
	in.SkillRef = "orafo.story-short@0.2.5"
	in.MethodSelection = MethodSelection{InstallID: installed.InstallID, ExpectedRevision: installed.Revision, DependencyLockID: installed.DependencyLockID}
	initial, e := f.a.Repo.PreviewStoryMethodInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.CreateStoryMethodInvocation(ctx, f.scope, CreateStoryMethodInvocationV1{Request: in, ExpectedPlanDigest: initial.PlanDigest}, f.a.Gateway); e != nil {
		t.Fatal(e)
	}
	v, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	blocks := append([]domain.ScriptBlock{}, v.Source.Document.Blocks...)
	blocks[1].Kind = "action"
	blocks[1].Text += "；旁白：带伞归家。字幕：回家。作者原稿 English 41c88c07-8f57-4aa6-a27f-8fca3d09efa9 😀"
	blocks = append(blocks, domain.ScriptBlock{ID: domain.ID(), Kind: "raw", Text: storyV3Unrelated, ContentRevision: 1})
	requirement, proposal := domain.ID(), domain.ID()
	operations := []domain.StoryMethodStructureOperationV1{
		{Kind: "script-save", Save: &domain.StoryMethodScriptSaveV1{Blocks: blocks, Scenes: v.Source.Document.Scenes}},
		{Kind: "requirement-upsert", Requirement: &domain.StoryMethodRequirementV1{ID: requirement, Text: "举伞", BlockID: blocks[1].ID, Start: 0, End: 2, Disposition: "active"}},
		{Kind: "shot-propose", Propose: &domain.StoryMethodShotProposeV1{ID: proposal, RequirementID: requirement, Title: "举伞", Description: "她在渡口举起伞", DurationSeconds: 4}},
		{Kind: "shot-apply", Apply: &domain.StoryMethodShotApplyV1{ProposalID: proposal, Confirmed: true}},
		{Kind: "subject-associate", Subject: &domain.StoryMethodSubjectV1{Kind: kind, Create: &domain.StoryMethodSubjectCreateV1{Title: "原主体", Description: domainImageAuthorText, Protection: "不加入商标；保护项 English 😀"}, RequirementIDs: []string{requirement}}},
	}
	for _, op := range operations {
		request := storyStepRequest(t, f, in.InvocationID, op)
		plan, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, request)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: plan}); e != nil {
			t.Fatal(e)
		}
	}
	action := storyStepRequest(t, f, in.InvocationID, operations[0]).Action
	check, e := f.s.CheckStoryMethodStructure(ctx, f.p, f.project.ID, action)
	if e != nil || !check.Ready {
		t.Fatal(check, e)
	}
	if _, e = f.s.AcceptStoryMethodStructure(ctx, f.p, f.project.ID, domain.StoryMethodStageReviewV1{Action: action, CheckerDigest: check.Digest, Reason: "逐项核对原稿与本镜映射"}); e != nil {
		t.Fatal(e)
	}
	v, e = f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	group := v.Groups[1]
	if len(group.Items) != 1 {
		t.Fatal("real direction source missing", group)
	}
	item := group.Items[0]
	a := domain.StoryMethodActionIdentityV1{SchemaVersion: 1, InvocationID: in.InvocationID, MessageID: domain.ID(), BranchID: f.project.BranchID, GroupID: group.ID, ItemID: item.ID, ExpectedInvocationRevision: v.Revision, ExpectedGroupRevision: group.Revision, ExpectedItemRevision: item.Revision, Generation: item.Generation, SourceDigest: v.SourceDigest}
	return f, in, StoryMethodMediaRequestV1{Action: a, SessionID: domain.ID(), Target: domain.FilmEntityRefV1{EntityID: v.Source.Document.SubjectReferences[0].EntityID, Revision: 1}, Generation: StoryMethodMediaGenerationV1{ReferenceSet: &domain.StoryReferenceSelectionV1{SchemaVersion: 1, Bindings: []domain.FilmRevisionRefV1{}}, Kind: "image", Prompt: domainImageAuthorText, Size: "1024x1024"}, Budget: Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 1000, MaxDurationSeconds: 300}}
}
