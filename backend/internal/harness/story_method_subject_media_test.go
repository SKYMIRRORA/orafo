package harness

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"strings"
	"testing"
)

func TestStoryMethodSubjectsPGRealDirectionRolesAndUnsupportedBinary(t *testing.T) {
	for _, kind := range []string{"prop", "location"} {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			wire := domainImageHTTP(t)
			f, in, r := storySubjectDirectionFixture(t, kind, func(f *promptFixture) { wire.configure(t, f) })
			preview := domainImageAdmitStory(t, f, r)
			if preview.Selection.Source.Target.Type != kind || len(preview.Selection.Source.Subjects) != 1 {
				t.Fatal("wrong real subject", preview.Selection.Source)
			}
			result, attempt := domainImageExecute(t, f, in.InvocationID, preview.RunID)
			domainImageCheckWire(t, wire, 0, attempt, []string{in.InvocationID, preview.RunID, r.Target.EntityID}, false)
			if !strings.Contains(attempt.Request.Messages[1].Content, "不加入商标；保护项 English 😀") {
				t.Fatal("author protection omitted")
			}
			accepted := domainImageAcceptStory(t, f, in.InvocationID, 1, preview.RunID, result)
			storyAdoptActualResult(t, f, in.InvocationID, 1, accepted.ResultID)
			storyAcceptActualGroup(t, f, in.InvocationID, 1)
			verifyStorySampleChoice(t, f, in.InvocationID)
			binding := domain.ID()
			step := domain.StoryMethodStepRequestV1{Action: storyItemAction(t, f, in.InvocationID, 2), Operation: domain.StoryMethodStructureOperationV1{Kind: "reference-direction", Direction: &domain.StoryMethodFirstFrameV1{BindingID: binding, ResultID: accepted.ResultID, Name: "已检查的原主体图"}}}
			plan, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, step)
			if e != nil {
				t.Fatal("fixed true direction preview", e)
			}
			var payload struct {
				Spec domain.ReferenceSpec `json:"spec"`
			}
			if e = json.Unmarshal(plan.Command.Payload, &payload); e != nil {
				t.Fatal(e)
			}
			role := map[string]string{"prop": "object", "location": "scene"}[kind]
			if payload.Spec.Role != role {
				t.Fatal("subject aliased", payload.Spec.Role)
			}
			if got, e := f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: plan}); e != nil || got.State != "applied" {
				t.Fatal(got, e)
			}
			view, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
			if e != nil {
				t.Fatal(e)
			}
			shot := view.Source.OrderedShots[0].Entity
			image := StoryMethodMediaRequestV1{Action: storyItemAction(t, f, in.InvocationID, 2), SessionID: domain.ID(), Target: domain.FilmEntityRefV1{EntityID: shot.ID, Revision: shot.Revision}, Generation: StoryMethodMediaGenerationV1{Kind: "image", Prompt: "保持原主体描述，不凭空添加文字", Size: "1024x1024", ImageBinding: &domain.FilmRevisionRefV1{ID: binding, Revision: 1}}, Budget: Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 1000, MaxDurationSeconds: 300}}
			if _, e = f.svc.PreviewStoryMethodMedia(ctx, f.scope, image); e == nil {
				t.Fatal("unsupported reference claimed consumed")
			}
			retire := domain.StoryMethodStepRequestV1{Action: storyItemAction(t, f, in.InvocationID, 2), Operation: domain.StoryMethodStructureOperationV1{Kind: "reference-retire", RetireReference: &domain.StoryMethodReferenceRetireV1{BindingID: binding, Revision: 1, Reason: "实际服务不支持此类图，明确只使用原文描述"}}}
			rp, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, retire)
			if e != nil {
				t.Fatal(e)
			}
			if got, e := f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: rp}); e != nil || got.State != "applied" {
				t.Fatal(got, e)
			}
			image.Action = storyItemAction(t, f, in.InvocationID, 2)
			image.Generation.ImageBinding = nil
			sample := domainImageAdmitStory(t, f, image)
			if len(sample.Selection.Source.Subjects) != 1 || sample.Selection.Source.Image != nil {
				t.Fatal("description-only scope missing")
			}
			_, sampleAttempt := domainImageExecute(t, f, in.InvocationID, sample.RunID)
			domainImageCheckWire(t, wire, 1, sampleAttempt, []string{in.InvocationID, sample.RunID, binding}, false)
			if !strings.Contains(sampleAttempt.Request.Messages[1].Content, domainImageAuthorText) || !strings.Contains(sampleAttempt.Request.Messages[1].Content, "保护项 English 😀") {
				t.Fatal("shot lost explicitly linked subject")
			}
			domainImageWireSave(t, "subject-"+kind+"-direction-attempt", attempt)
			domainImageWireSave(t, "subject-"+kind+"-shot-attempt", sampleAttempt)
		})
	}
}
func storySubjectDirectionFixture(t *testing.T, kind string, configure ...func(*promptFixture)) (*promptFixture, StoryMethodInvocationRequestV1, StoryMethodMediaRequestV1) {
	t.Helper()
	ctx := context.Background()
	f, in := storyMethodPGFixture(t)
	in.Input.Sound = "silent"
	if len(configure) > 0 {
		methodApply(t, f, methodPreviewCommand(t, f, "install.disable", in.MethodSelection.InstallID, ""))
		for _, change := range configure {
			change(f)
		}
		enabled := methodApply(t, f, methodPreviewCommand(t, f, "install.enable", in.MethodSelection.InstallID, in.SkillRef))
		in.MethodSelection.ExpectedRevision = enabled.Revision
		in.MethodSelection.DependencyLockID = enabled.DependencyLockID
	}
	installed := methodEnabled(t, f, builtinStoryShortV021())
	in.SkillRef = "orafo.story-short@0.2.1"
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
	requirement, proposal := domain.ID(), domain.ID()
	operations := []domain.StoryMethodStructureOperationV1{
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
	return f, in, StoryMethodMediaRequestV1{Action: a, SessionID: domain.ID(), Target: domain.FilmEntityRefV1{EntityID: v.Source.Document.SubjectReferences[0].EntityID, Revision: 1}, Generation: StoryMethodMediaGenerationV1{Kind: "image", Prompt: domainImageAuthorText, Size: "1024x1024"}, Budget: Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 1000, MaxDurationSeconds: 300}}
}
