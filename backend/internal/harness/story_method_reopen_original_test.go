package harness

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func TestStoryMethodReopenPGOldBuiltinOriginalIdeaRemainsFixed(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		raw, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(raw), "STORY_ORIGINAL_627") || !strings.Contains(string(raw), "story_outline_preview") {
			t.Error("original scalar/tool missing")
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "synthetic-story-method", "choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "tool_calls": []gateway.ToolCall{storyCall()}}, "finish_reason": "tool_calls"}}, "usage": map[string]any{"prompt_tokens": 12, "completion_tokens": 21}})
	}))
	defer server.Close()
	f, in := storyMethodPGFixture(t, func(f *promptFixture) {
		f.a.Gateway.Text = gateway.Channel{Endpoint: server.URL, Model: "mock-text", APIKey: "synthetic-only", AllowHTTP: true}
		f.a.Gateway.Client = server.Client()
	})
	installed := methodEnabled(t, f, builtinStoryShortV021())
	in.SkillRef = "orafo.story-short@0.2.1"
	in.MethodSelection = MethodSelection{InstallID: installed.InstallID, ExpectedRevision: installed.Revision, DependencyLockID: installed.DependencyLockID}
	ctx := context.Background()
	f.a.Repo.ConfigureStoryOutlineStore()
	brief, e := f.a.Repo.StoryOutlineContext(ctx, f.scope)
	if e != nil {
		t.Fatal(e)
	}
	in.Input.Saved = nil
	in.Input.Original = &domain.StoryMethodOriginalIdeaV1{Idea: "STORY_ORIGINAL_627 修钟人带父亲的旧钟回海岛。<>&😀", BriefID: brief.Brief.BriefID, BriefRevision: brief.Brief.Revision, BriefDigest: brief.BriefDigest}
	p, e := f.a.Repo.PreviewStoryMethodInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	_, e = f.a.Repo.CreateStoryMethodInvocation(ctx, f.scope, CreateStoryMethodInvocationV1{Request: in, ExpectedPlanDigest: p.PlanDigest}, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	request := StoryMethodIdeaRequestV1{Action: storyItemAction(t, f, in.InvocationID, 0), SessionID: domain.ID(), Budget: domain.StoryOutlineBudget{MaxSteps: 1, MaxOutputTokens: 4096, MaxDurationSeconds: 120}}
	preview, e := f.svc.PreviewStoryMethodIdea(ctx, f.scope, request)
	if e != nil {
		t.Fatal(e)
	}
	create := CreateStoryMethodIdeaV1{Request: request, ExpectedPreviewDigest: preview.Digest}
	admitted, e := f.svc.CreateStoryMethodIdea(ctx, f.scope, create)
	if e != nil || admitted.State != "applied" {
		t.Fatal(admitted, e)
	}
	original, e := f.a.Repo.StoryMethodIdeaReceipt(ctx, f.scope, in.InvocationID, request.Action.MessageID)
	if e != nil || !reflect.DeepEqual(original, admitted) {
		t.Fatal("original receipt", e)
	}
	before := storyCount(t, f.s, "commands")
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	d := tick.Dispatch[0]
	if _, e = f.a.SetState(ctx, StateChange{RunID: d.RunID, State: Running}); e != nil {
		t.Fatal(e)
	}
	result, e := f.a.ExecuteStep(ctx, StepInput{RunID: d.RunID, Step: 1})
	if e != nil || result.Outcome != "completed" || result.Result.Outcome != "story_method_outline_candidate" {
		t.Fatal(result, e)
	}
	if _, e = f.a.SetState(ctx, StateChange{RunID: d.RunID, State: Succeeded, Reason: "typed candidate only"}); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, d); e != nil {
		t.Fatal(e)
	}
	run, e := f.a.Repo.Get(ctx, d.RunID)
	if e != nil {
		t.Fatal(e)
	}
	proposals, e := f.a.Repo.StoryOutlineProposals(ctx, run)
	if e != nil || len(proposals) != 1 {
		t.Fatal(proposals, e)
	}
	view, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || view.Groups[0].Items[0].State != "waiting_review" || view.Groups[0].State == "accepted" {
		t.Fatal(view, e)
	}
	if _, e = f.a.Repo.Transition(ctx, run.ID, Queued, "do not redispatch saved proposal"); e == nil {
		t.Fatal("candidate reset to queued")
	}
	if _, e = f.a.ExecuteStep(ctx, StepInput{RunID: d.RunID, Step: 1}); e != nil {
		t.Fatal(e)
	}
	if calls.Load() != 1 || storyCount(t, f.s, "commands") != before {
		t.Fatal("candidate triggered duplicate provider/business mutation")
	}
	ctx = data.WithStoryOutlineProposalResolver(ctx, f.a.Repo.ResolveStoryOutlineProposal)
	op := domain.StoryMethodStructureOperationV1{Kind: "outline-apply", Outline: &domain.StoryMethodOutlineApplyV1{Proposal: domain.StoryOutlineProposalRef{RunID: run.ID, ProposalID: proposals[0].Proposal.ID}, Draft: domain.StoryOutlineDraft{Revision: 1, Suggestion: proposals[0].Proposal.Suggestion, SelectedSceneKeys: []string{"scene-a"}, SelectedShotKeys: []string{"shot-a"}}}}
	step := storyStepRequest(t, f, in.InvocationID, op)
	if _, e = f.s.PreviewStoryOutline(ctx, f.p, f.project.ID, domain.StoryOutlineRequest{SchemaVersion: 1, CommandID: domain.ID(), BranchID: f.scope.BranchID, Proposal: op.Outline.Proposal, Draft: op.Outline.Draft}); e == nil {
		t.Fatal("ordinary story route bypassed method parent")
	}
	plan, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, step)
	if e != nil {
		t.Fatal("apply preview", e)
	}
	twice, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, step)
	if e != nil || !reflect.DeepEqual(plan, twice) {
		t.Fatal("unstable preview", e)
	}
	if plan.BeforeSource != nil || plan.BeforeOriginal == nil || plan.AfterSource.Source.OriginOutlineCommandID != plan.Command.CommandID || storyCount(t, f.s, "commands") != before {
		t.Fatal("false origin or preview mutation")
	}
	received, e := f.s.ReserveStoryMethodStep(ctx, f.p, f.project.ID, plan)
	if e != nil || received.State != "received" {
		t.Fatal(received, e)
	}
	read, e := f.s.StoryMethodStepReceipt(ctx, f.p, f.project.ID, f.scope.BranchID, in.InvocationID, step.Action.MessageID)
	if e != nil || read.State != "received" || storyCount(t, f.s, "commands") != before {
		t.Fatal("GET mutated", read, e)
	}
	leases := storyEditLeaseProofs(t, f, in.InvocationID, plan.RequiredEditLeases)
	applied, e := f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: plan, EditLeases: leases})
	if e != nil || applied.State != "applied" {
		t.Fatal("apply", applied.State, e)
	}
	again, e := f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: plan, EditLeases: leases})
	if e != nil || !reflect.DeepEqual(again, applied) {
		t.Fatal("replayed changed", e)
	}
	view, e = f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || view.Source == nil || view.Source.Source.Kind != "outline-script" || len(view.Source.OrderedShots) != 1 || view.SourceDigest != plan.AfterSourceDigest {
		t.Fatal("actual source", view, e)
	}
	if view.Groups[0].State == "accepted" {
		t.Fatal("application accepted whole stage")
	}
	action := storyItemAction(t, f, in.InvocationID, 0)
	check, e := f.s.CheckStoryMethodStructure(ctx, f.p, f.project.ID, action)
	if e != nil || !check.Ready {
		t.Fatal("structure check", check, e)
	}
	if _, e = f.s.AcceptStoryMethodStructure(ctx, f.p, f.project.ID, domain.StoryMethodStageReviewV1{Action: action, CheckerDigest: check.Digest, Reason: "已阅读并核对原话、人稿和真实分镜来源"}); e != nil {
		t.Fatal(e)
	}
	view, e = f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || view.Groups[0].State != "accepted" || view.Groups[1].State != "waiting_input" {
		t.Fatal(view, e)
	}
	if calls.Load() != 1 || storyCount(t, f.s, "commands") != before+1 {
		t.Fatal("unexpected model or business writes")
	}

	beforeRun, e := f.a.Repo.Get(ctx, run.ID)
	if e != nil {
		t.Fatal(e)
	}
	var beforeAttempts []byte
	if e = f.s.Pool.QueryRow(ctx, `SELECT COALESCE(jsonb_agg(to_jsonb(a) ORDER BY step),'[]') FROM runtime_attempts a WHERE run_id=$1`, run.ID).Scan(&beforeAttempts); e != nil {
		t.Fatal(e)
	}
	reopen := domain.StoryMethodReopenRequestV1{Action: storyItemAction(t, f, in.InvocationID, 0), Reason: "原话已经成稿；明确返回补充原物件"}
	reopenPlan, e := f.s.PreviewStoryMethodReopen(ctx, f.p, f.project.ID, reopen)
	if e != nil {
		t.Fatal(e)
	}
	if got, e := f.s.ExecuteStoryMethodReopen(ctx, f.p, f.project.ID, domain.ExecuteStoryMethodReopenV1{Plan: reopenPlan}); e != nil || got.State != "applied" {
		t.Fatal(got, e)
	}
	view, e = f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	reqID := view.Source.Document.Requirements[0].ID
	subject := domain.StoryMethodStructureOperationV1{Kind: "subject-associate", Subject: &domain.StoryMethodSubjectV1{Kind: "prop", Create: &domain.StoryMethodSubjectCreateV1{Title: "父亲的旧钟", Description: "原话中的旧钟", Protection: "不擅改为新钟"}, RequirementIDs: []string{reqID}}}
	subjectPlan, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, storyStepRequest(t, f, in.InvocationID, subject))
	if e != nil {
		t.Fatal(e)
	}
	if got, e := f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: subjectPlan}); e != nil || got.State != "applied" {
		t.Fatal(got, e)
	}
	afterRun, e := f.a.Repo.Get(ctx, run.ID)
	if e != nil || !reflect.DeepEqual(beforeRun, afterRun) {
		t.Fatal("old text Run/render/result changed", e)
	}
	var afterAttempts []byte
	if e = f.s.Pool.QueryRow(ctx, `SELECT COALESCE(jsonb_agg(to_jsonb(a) ORDER BY step),'[]') FROM runtime_attempts a WHERE run_id=$1`, run.ID).Scan(&afterAttempts); e != nil || string(beforeAttempts) != string(afterAttempts) {
		t.Fatal("old model Attempt changed", e)
	}
	if calls.Load() != 1 {
		t.Fatal("reopen/subject dispatched model")
	}
}
