package harness

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"strings"
	"testing"
)

func domainImageStoryReadyFixture(t *testing.T, sound string, configure ...func(*promptFixture)) (*promptFixture, StoryMethodInvocationRequestV1, StoryMethodMediaRequestV1) {
	t.Helper()
	ctx := context.Background()
	f, in := storyMethodPGFixture(t)
	in.Input.Sound = sound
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
	character := domain.ID()
	c := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Type: "entity.create", Payload: marshal(domain.Row{"id": character, "type": "character", "title": "渡口女孩", "content": domainImageAuthorText})}
	if _, e := f.s.Execute(ctx, f.p, c); e != nil {
		t.Fatal(e)
	}
	v, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	blocks := append([]domain.ScriptBlock{}, v.Source.Document.Blocks...)
	blocks[1].SpeakerEntityID = character
	requirement, proposal := domain.ID(), domain.ID()
	operations := []domain.StoryMethodStructureOperationV1{
		{Kind: "script-save", Save: &domain.StoryMethodScriptSaveV1{Blocks: blocks, Scenes: v.Source.Document.Scenes}},
		{Kind: "requirement-upsert", Requirement: &domain.StoryMethodRequirementV1{ID: requirement, Text: "举伞", BlockID: blocks[1].ID, Start: 0, End: 2, Disposition: "active"}},
		{Kind: "shot-propose", Propose: &domain.StoryMethodShotProposeV1{ID: proposal, RequirementID: requirement, Title: "举伞", Description: "她在渡口举起伞", DurationSeconds: 4}},
		{Kind: "shot-apply", Apply: &domain.StoryMethodShotApplyV1{ProposalID: proposal, Confirmed: true}},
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
	return f, in, StoryMethodMediaRequestV1{Action: a, SessionID: domain.ID(), Target: domain.FilmEntityRefV1{EntityID: character, Revision: 1}, Generation: StoryMethodMediaGenerationV1{Kind: "image", Prompt: domainImageAuthorText, Size: "1024x1024"}, Budget: Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 1000, MaxDurationSeconds: 300}}
}

func domainImageConfirmFixture(t *testing.T, f *promptFixture, id string) {
	t.Helper()
	ctx := context.Background()
	r := characterCurrent(t, f, id)
	body := domain.DetailBody{SchemaVersion: 1, Name: "合成验收角色", SourceNature: "creative", SourceNote: "明确虚构角色人工填写", Fields: map[string]domain.DetailValue{"distinctiveTraits": {Value: domainImageAuthorText, Knowledge: "known"}, "bodyDescription": {Knowledge: "unknown"}, "identityDescription": {Knowledge: "unknown"}}}
	req := domain.CharacterMethodIdentityRequestV1{Action: domain.CharacterMethodActionV1{SchemaVersion: 1, InvocationID: id, MessageID: domain.ID(), BranchID: f.project.BranchID, ExpectedRevision: r.Revision, SourceDigest: r.SourceDigest}, Kind: "identity.save", DocumentID: domain.ID(), Body: &body, Reason: "人工填写并保存原识别特征"}
	saved, e := f.s.ExecuteCharacterMethodIdentity(ctx, f.p, f.project.ID, req, nil)
	if e != nil || saved.State != "applied" {
		t.Fatal(saved, e)
	}
	req.Action.MessageID = domain.ID()
	req.Action.ExpectedRevision = saved.Revision
	req.Action.SourceDigest = saved.SourceDigest
	req.Kind = "identity.confirm"
	req.Body = nil
	req.VersionID = saved.VersionID
	req.ExpectedDocumentRevision = saved.DocumentRevision
	req.Reason = "逐字段阅读后明确确认身份"
	confirmed, e := f.s.ExecuteCharacterMethodIdentity(ctx, f.p, f.project.ID, req, nil)
	if e != nil || confirmed.State != "applied" {
		t.Fatal(confirmed, e)
	}
}

func TestDomainImageMaterialCharacterTextProposalRetainsOriginalRunAndHumanGate(t *testing.T) {
	f, in := characterMethodPGFixture(t)
	ctx := context.Background()
	installed := methodEnabled(t, f, builtinCharacterPackageV101())
	in.SkillRef = "orafo.character-package@1.0.1"
	in.MethodSelection = MethodSelection{InstallID: installed.InstallID, ExpectedRevision: installed.Revision, DependencyLockID: installed.DependencyLockID}
	in.Input.IdentityProposalTokens = 1000
	in.Input.Budget.MaxOutputTokens = 1000
	in.Input.Budget.MaxProviderOperations++
	plan, e := f.a.Repo.PreviewCharacterMethodInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	if receipt, err := f.a.Repo.CreateCharacterMethodInvocation(ctx, f.scope, CreateCharacterMethodInvocationV1{Request: in, ExpectedPlanDigest: plan.PlanDigest}, f.a.Gateway); err != nil || receipt.State != "accepted" {
		t.Fatal(receipt, err)
	}
	req := characterMediaRequest(t, f, in.InvocationID, "identity-proposal")
	preview, e := f.svc.PreviewCharacterMethodMedia(ctx, f.scope, req)
	if e != nil {
		t.Fatal(e)
	}
	got, e := f.svc.CreateCharacterMethodMedia(ctx, f.scope, CreateCharacterMethodMediaV1{Request: req, ExpectedPreviewDigest: preview.Digest})
	if e != nil || got.State != "applied" {
		t.Fatal(got, e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	if _, e = f.a.Repo.Transition(ctx, preview.RunID, Running, ""); e != nil {
		t.Fatal(e)
	}
	result, e := f.a.ExecuteStep(ctx, StepInput{RunID: preview.RunID, Step: 1})
	if e != nil || result.Outcome != "completed" {
		t.Fatal(result, e)
	}
	var op string
	if e = f.s.Pool.QueryRow(ctx, `SELECT operation_id FROM runtime_attempts WHERE run_id=$1 AND step=1`, preview.RunID).Scan(&op); e != nil {
		t.Fatal(e)
	}
	attempt, e := f.a.Repo.Attempt(ctx, op)
	if e != nil || attempt.Render.Compiler == domainVisualImageCompiler || attempt.Request.Modality != "text" || len(attempt.Request.Messages) != 1 || !strings.Contains(attempt.Request.Messages[0].Content, in.Input.Source.Description) {
		t.Fatal("text proposal changed", e)
	}
	domainImageWireSave(t, "character-text-proposal-attempt", attempt)
	if _, e = f.a.Repo.Transition(ctx, preview.RunID, Succeeded, ""); e != nil {
		t.Fatal(e)
	}
	before, e := f.a.Repo.Get(ctx, preview.RunID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	after, e := f.a.Repo.Get(ctx, preview.RunID)
	if e != nil || !reflect.DeepEqual(before.Result, after.Result) {
		t.Fatal("finish changed original provider receipt", e)
	}
	r := characterCurrent(t, f, in.InvocationID)
	if r.Stage != "identity" || r.Source.Identity != nil || r.UsedBudget.ReservedOutputTokens != 1000 || r.UsedBudget.LocalOperations != 1 || f.calls.Load() != 1 {
		t.Fatal("proposal inferred identity or duplicate provider/budget", r.Stage, r.Source.Identity, r.UsedBudget, f.calls.Load())
	}
	var raw []byte
	if e = f.s.Pool.QueryRow(ctx, `SELECT candidate FROM character_method_generations WHERE run_id=$1`, preview.RunID).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	var proof CharacterMethodMediaResultV1
	if json.Unmarshal(raw, &proof) != nil || proof.OriginalResult.Text == "" || proof.Image != nil {
		t.Fatal("original text proposal missing", string(raw))
	}
}
