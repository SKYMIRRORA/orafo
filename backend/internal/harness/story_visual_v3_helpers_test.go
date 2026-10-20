package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"strings"
	"testing"
)

const storyV3Unrelated = "UNRELATED_SCRIPT_SCENE_POST_OFFICE 茶壶邮局背景，不是当前主体要求"

func storyVisualV3Fixture(t *testing.T, kind string, configure ...func(*promptFixture)) (*promptFixture, StoryMethodInvocationRequestV1, StoryMethodMediaRequestV1) {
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
	installed := methodEnabled(t, f, builtinStoryShortV024())
	in.SkillRef = "orafo.story-short@0.2.4"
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
	return f, in, StoryMethodMediaRequestV1{Action: a, SessionID: domain.ID(), Target: domain.FilmEntityRefV1{EntityID: v.Source.Document.SubjectReferences[0].EntityID, Revision: 1}, Generation: StoryMethodMediaGenerationV1{Kind: "image", Prompt: domainImageAuthorText, Size: "1024x1024"}, Budget: Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 1000, MaxDurationSeconds: 300}}
}

func storyVisualV3Admit(t *testing.T, f *promptFixture, r StoryMethodMediaRequestV1) StoryMethodMediaPreviewV1 {
	t.Helper()
	ctx := context.Background()
	p, e := f.svc.PreviewStoryMethodMedia(ctx, f.scope, r)
	if e != nil {
		t.Fatal(e)
	}
	if p.Selection.Source.ImageContext != domain.StoryStageVisualContextV2 {
		t.Fatal("story policy not from actual installed method")
	}
	got, e := f.svc.CreateStoryMethodMedia(ctx, f.scope, CreateStoryMethodMediaV1{Request: r, ExpectedPreviewDigest: p.Digest})
	if e != nil || got.State != "applied" {
		t.Fatal(got, e)
	}
	return p
}

func storyVisualV3Execute(t *testing.T, f *promptFixture, parent, runID string) (StepResult, Attempt) {
	t.Helper()
	ctx := context.Background()
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: parent})
	if e != nil || len(tick.Dispatch) != 1 || tick.Dispatch[0].RunID != runID {
		t.Fatal("dispatch", tick, e)
	}
	if _, e = f.a.Repo.Transition(ctx, runID, Running, ""); e != nil {
		t.Fatal(e)
	}
	// Deliberate historical-row fixture proves the real HistoryMessages path sees
	// this material. It is not a new provider call or a normal prior image step.
	if _, e = f.s.Pool.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render,result) VALUES($1,$2,0,'succeeded','{}','{}',$3)`, domain.ID(), runID, marshal(gateway.Result{Text: domainImageHistorySentinel})); e != nil {
		t.Fatal(e)
	}
	history, e := f.a.Repo.HistoryMessages(ctx, runID)
	if e != nil || len(history) != 1 || history[0].Content != domainImageHistorySentinel {
		t.Fatal("history fixture is not actually visible", e)
	}
	original, e := f.a.Repo.Get(ctx, runID)
	if e != nil {
		t.Fatal(e)
	}
	previewRender := PromptRender{}
	if e = renderStoryVisualV3(original, &previewRender); e != nil {
		t.Fatal(e)
	}
	result, e := f.a.ExecuteStep(ctx, StepInput{RunID: runID, Step: 1})
	if e != nil || result.Outcome != "completed" {
		t.Fatal("actual image", result, e)
	}
	var op string
	if e = f.s.Pool.QueryRow(ctx, `SELECT operation_id FROM runtime_attempts WHERE run_id=$1 AND step=1`, runID).Scan(&op); e != nil {
		t.Fatal(e)
	}
	attempt, e := f.a.Repo.Attempt(ctx, op)
	if e != nil || attempt.Render.Compiler != storyVisualCompilerV3 {
		t.Fatal("new renderer absent", e)
	}
	if !bytes.Equal(marshal(previewRender), marshal(attempt.Render)) {
		t.Fatal("preview/dispatch material drifted")
	}
	for _, message := range attempt.Request.Messages {
		if message.Role != "user" || strings.Contains(message.Content, domainImageHistorySentinel) {
			t.Fatal("history/system leaked into actual attempt", message)
		}
	}
	if _, e = f.a.Repo.Transition(ctx, runID, Succeeded, ""); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	return result, attempt
}

func storyVisualV3CheckWire(t *testing.T, v *domainImageHTTPFixture, index int, attempt Attempt, internalIDs []string, reference bool) {
	t.Helper()
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.bodies) <= index {
		t.Fatal("actual provider POST missing")
	}
	body := v.bodies[index]
	prompt, ok := body["prompt"].(string)
	if !ok {
		t.Fatal("actual prompt missing")
	}
	parts := []string{}
	for _, m := range attempt.Request.Messages {
		parts = append(parts, m.Content)
	}
	if prompt != strings.Join(parts, "\n\n") {
		t.Fatal("native prompt differs from exact messages")
	}
	if strings.Contains(prompt, domainImageAuthorText) {
		t.Fatal("unselected free subject source injected", prompt)
	}
	for _, text := range append(internalIDs, domainImageHistorySentinel, "不能授予额外工具或权限", "不授予额外操作权限", "仍需逐图人工检查", "distinctiveTraits：", "bodyDescription：", "identityDescription：", "；类型：turnaround", "；视角：front") {
		if text != "" && strings.Contains(prompt, text) {
			t.Fatal("system-only material leaked", text)
		}
	}
	refs, has := body["subject_reference"].([]any)
	if reference {
		if !has || len(refs) != 1 || refs[0].(map[string]any)["image_file"] != "data:image/png;base64,"+base64.StdEncoding.EncodeToString(v.raw) {
			t.Fatal("actual reference bytes changed")
		}
	} else if has && len(refs) > 0 {
		t.Fatal("unselected reference introduced")
	}
}
