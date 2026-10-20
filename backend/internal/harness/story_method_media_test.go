package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"orafo/internal/domain"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func storyDirectionReadyFixture(t *testing.T, configure ...func(*promptFixture)) (*promptFixture, StoryMethodInvocationRequestV1, StoryMethodMediaRequestV1) {
	return storyDirectionReadyRouteFixture(t, "voice", configure...)
}
func storyDirectionReadyRouteFixture(t *testing.T, sound string, configure ...func(*promptFixture)) (*promptFixture, StoryMethodInvocationRequestV1, StoryMethodMediaRequestV1) {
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
	initial, e := f.a.Repo.PreviewStoryMethodInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.CreateStoryMethodInvocation(ctx, f.scope, CreateStoryMethodInvocationV1{Request: in, ExpectedPlanDigest: initial.PlanDigest}, f.a.Gateway); e != nil {
		t.Fatal(e)
	}
	character := domain.ID()
	c := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Type: "entity.create", Payload: marshal(domain.Row{"id": character, "type": "character", "title": "渡口女孩", "content": "短发，持深蓝雨伞"})}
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
	return f, in, StoryMethodMediaRequestV1{Action: a, SessionID: domain.ID(), Target: domain.FilmEntityRefV1{EntityID: character, Revision: 1}, Generation: StoryMethodMediaGenerationV1{Kind: "image", Prompt: "按原稿核对人物方向，深蓝雨伞保持", Size: "1536x1024"}, Budget: Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 1000, MaxDurationSeconds: 300}}
}

func TestStoryMethodPGMediaConcurrentAdmissionGETOriginalAndDispatch(t *testing.T) {
	f, in, r := storyDirectionReadyFixture(t)
	ctx := context.Background()
	preview, e := f.svc.PreviewStoryMethodMedia(ctx, f.scope, r)
	if e != nil {
		t.Fatal(e)
	}
	if preview.Selection.Source.Source.Kind != "saved-script" || preview.Selection.Source.Source.OriginOutlineCommandID != "" || preview.Selection.Source.Target.ID != r.Target.EntityID || preview.Selection.Source.Stage != "direction" {
		t.Fatal("fake or wrong source", preview.Selection.Source)
	}
	request := CreateStoryMethodMediaV1{Request: r, ExpectedPreviewDigest: preview.Digest}
	results := make(chan StoryMethodMediaReceiptV1, 5)
	errs := make(chan error, 5)
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, e := f.svc.CreateStoryMethodMedia(ctx, f.scope, request)
			results <- v
			errs <- e
		}()
	}
	wg.Wait()
	close(results)
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	var original StoryMethodMediaReceiptV1
	for v := range results {
		if original.Request == nil {
			original = v
		} else if !reflect.DeepEqual(original, v) {
			t.Fatal("concurrent receipt identity changed")
		}
	}
	if original.State != "applied" || original.Preview.RunID != preview.RunID {
		t.Fatal(original)
	}
	for i := 0; i < 3; i++ {
		read, e := f.a.Repo.StoryMethodMediaReceipt(ctx, f.scope, in.InvocationID, r.Action.MessageID)
		if e != nil || !reflect.DeepEqual(original, read) {
			t.Fatal("GET original mismatch", e)
		}
	}
	var runs, ops, outbox int
	if e = f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs WHERE id=$1),(SELECT count(*) FROM story_method_operations WHERE run_id=$1),(SELECT count(*) FROM runtime_outbox WHERE run_id=$1)`, preview.RunID).Scan(&runs, &ops, &outbox); e != nil || runs != 1 || ops != 1 || outbox != 0 {
		t.Fatal("duplicate scheduler/admission", runs, ops, outbox, e)
	}
	if f.calls.Load() != 0 {
		t.Fatal("preview/admission/GET called a provider")
	}
	run, e := f.a.Repo.Get(ctx, preview.RunID)
	if e != nil || validateStoryMethodMediaRun(run) != nil || run.FilmSelection != nil || run.StoryOutlineSelection != nil {
		t.Fatal("wrong frozen runtime", e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 || tick.Dispatch[0].RunID != run.ID || tick.Dispatch[0].Domain == nil || tick.Dispatch[0].Provider || tick.Dispatch[0].ExecutionKind != "creative-run" {
		t.Fatal("actual original workflow dispatch missing", tick, e)
	}
	replay, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || !reflect.DeepEqual(tick.Dispatch, replay.Dispatch) {
		t.Fatal("lost dispatch reply changed identity", e)
	}
	active, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID, ActiveRuns: []string{run.ID}})
	if e != nil || len(active.Dispatch) != 0 {
		t.Fatal("active original re-dispatched", e)
	}
	if _, e = f.a.Repo.AcceptInput(ctx, Input{MessageID: domain.ID(), RunID: run.ID, Kind: "steer", Text: "changed", ExpectedPlanRevision: 1}); e == nil {
		t.Fatal("generic input changed method run")
	}
	// A terminal known failure is projected with its real Run reason. This is
	// an orchestration-state test, not a claim of successful generated media.
	if _, e = f.a.SetState(ctx, StateChange{RunID: run.ID, State: Failed, Reason: "SYNTHETIC_CONFIG_DENIED"}); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	before, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || before.Groups[1].Items[0].State != "failed" {
		t.Fatal(before, e)
	}
	if e = f.a.ProductionChildFailed(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	after, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("late callback changed known outcome", e)
	}
}

func TestStoryMethodPGMediaForeignActorAndSourceChangeBlockNewDispatch(t *testing.T) {
	f, in, r := storyDirectionReadyFixture(t)
	ctx := context.Background()
	preview, e := f.svc.PreviewStoryMethodMedia(ctx, f.scope, r)
	if e != nil {
		t.Fatal(e)
	}
	request := CreateStoryMethodMediaV1{Request: r, ExpectedPreviewDigest: preview.Digest}
	accepted, e := f.svc.CreateStoryMethodMedia(ctx, f.scope, request)
	if e != nil {
		t.Fatal(e)
	}
	foreign := f.scope
	foreign.ActorID = domain.ID()
	if _, e = f.a.Repo.StoryMethodMediaReceipt(ctx, foreign, in.InvocationID, r.Action.MessageID); e == nil {
		t.Fatal("foreign actor obtained canonical proof")
	}
	c := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Type: "entity.update", Payload: marshal(domain.Row{"id": r.Target.EntityID, "content": "方法外修改了人物"}), Scope: domain.Scope{EntityIDs: []string{r.Target.EntityID}}, ExpectedRevisions: map[string]int64{r.Target.EntityID: 1}}
	if _, e = f.s.Execute(ctx, f.p, c); e != nil {
		t.Fatal(e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 0 {
		t.Fatal("changed source dispatched", tick, e)
	}
	read, e := f.svc.CreateStoryMethodMedia(ctx, f.scope, request)
	if e != nil || !reflect.DeepEqual(read, accepted) {
		t.Fatal("accepted receipt downgraded after source edit", e)
	}
	if f.calls.Load() != 0 {
		t.Fatal("source conflict sent provider")
	}
}

func TestStoryMethodPGActualImageBytesHumanAcceptAndLateCallback(t *testing.T) {
	ctx := context.Background()
	var calls atomic.Int32
	var raw bytes.Buffer
	if e := png.Encode(&raw, image.NewRGBA(image.Rect(0, 0, 1536, 1024))); e != nil {
		t.Fatal(e)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var body map[string]any
		if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
			t.Error(e)
		}
		prompt, _ := body["prompt"].(string)
		if !strings.Contains(prompt, "深蓝雨伞") || !strings.Contains(prompt, "她举起伞") {
			t.Error("actual source bytes absent", prompt)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"image_base64": []string{base64.StdEncoding.EncodeToString(raw.Bytes())}}})
	}))
	defer server.Close()
	f, in, request := storyDirectionReadyFixture(t, func(f *promptFixture) { f.a.Gateway.Image.Endpoint = server.URL; f.a.Gateway.Client = server.Client() })
	preview, e := f.svc.PreviewStoryMethodMedia(ctx, f.scope, request)
	if e != nil {
		t.Fatal(e)
	}
	admitted, e := f.svc.CreateStoryMethodMedia(ctx, f.scope, CreateStoryMethodMediaV1{Request: request, ExpectedPreviewDigest: preview.Digest})
	if e != nil {
		t.Fatal(e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	dispatch := tick.Dispatch[0]
	if _, e = f.a.SetState(ctx, StateChange{RunID: dispatch.RunID, State: Running, Reason: "actual workflow state fixture"}); e != nil {
		t.Fatal(e)
	}
	result, e := f.a.ExecuteStep(ctx, StepInput{RunID: dispatch.RunID, Step: 1})
	if e != nil || result.Outcome != "completed" || len(result.Result.ArtifactRefs) != 1 {
		t.Fatal(result, e)
	}
	if calls.Load() != 1 {
		t.Fatal("not one actual synthetic request", calls.Load())
	}
	if _, e = f.a.SetState(ctx, StateChange{RunID: dispatch.RunID, State: Succeeded, Reason: "original candidate stored"}); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, dispatch); e != nil {
		t.Fatal(e)
	}
	current, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	group := current.Groups[1]
	item := group.Items[0]
	if item.State != "waiting_review" || group.State == "accepted" {
		t.Fatal("provider success pretended human acceptance", group)
	}
	a := domain.StoryMethodActionIdentityV1{SchemaVersion: 1, InvocationID: in.InvocationID, MessageID: domain.ID(), BranchID: f.project.BranchID, GroupID: group.ID, ItemID: item.ID, ExpectedInvocationRevision: current.Revision, ExpectedGroupRevision: group.Revision, ExpectedItemRevision: item.Revision, Generation: item.Generation, SourceDigest: current.SourceDigest}
	checkRequest := StoryMethodCandidateRequestV1{Action: a, RunID: dispatch.RunID, TakeID: strings.TrimPrefix(result.Result.ArtifactRefs[0], "take:")}
	check, e := f.svc.CheckStoryMethodCandidate(ctx, f.scope, checkRequest)
	if e != nil || !check.Ready || check.SHA256 != imageHash(raw.Bytes()) || check.Width != 1536 || check.Height != 1024 {
		t.Fatal(check, e)
	}
	readBytes, e := f.a.LoadAsset(ctx, f.scope, check.AssetID)
	if e != nil || !bytes.Equal(readBytes, raw.Bytes()) {
		t.Fatal("actual original bytes changed", e)
	}
	accept := AcceptStoryMethodCandidateV1{Request: checkRequest, ExpectedCheckerDigest: check.Digest, Reason: "已查看实际图片，人物与深蓝雨伞方向满足原稿；仍待全组确认"}
	receipt, e := f.svc.AcceptStoryMethodCandidate(ctx, f.scope, accept)
	if e != nil || receipt.State != "applied" {
		t.Fatal(receipt, e)
	}
	read, e := f.a.Repo.StoryMethodCandidateReceipt(ctx, f.scope, in.InvocationID, a.MessageID)
	if e != nil || !reflect.DeepEqual(read, receipt) {
		t.Fatal("accept GET lost identity", e)
	}
	retry, e := f.svc.AcceptStoryMethodCandidate(ctx, f.scope, accept)
	if e != nil || !reflect.DeepEqual(retry, receipt) {
		t.Fatal("accept retry changed", e)
	}
	before, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, dispatch); e != nil {
		t.Fatal(e)
	}
	if e = f.a.ProductionChildFailed(ctx, dispatch); e != nil {
		t.Fatal(e)
	}
	after, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("late callback changed human acceptance", e)
	}
	if after.Groups[1].Items[0].State != "accepted" || after.Groups[1].State == "accepted" || after.Groups[2].State != "blocked" {
		t.Fatal("item acceptance bypassed group review", after.Groups)
	}
	again, e := f.a.Repo.StoryMethodMediaReceipt(ctx, f.scope, in.InvocationID, request.Action.MessageID)
	if e != nil || !reflect.DeepEqual(again, admitted) || calls.Load() != 1 {
		t.Fatal("recovery produced duplicate", e)
	}
	storyAdoptActualResult(t, f, in.InvocationID, 1, receipt.ResultID)
	groupAction := storyGroupAction(t, f, in.InvocationID, 1)
	if _, e = f.svc.CheckStoryMethodGroup(ctx, f.scope, groupAction, true); e == nil {
		t.Fatal("actual direction subject skipped by empty confirmation")
	}
	groupCheck, e := f.svc.CheckStoryMethodGroup(ctx, f.scope, groupAction, false)
	if e != nil || !groupCheck.Ready || len(groupCheck.Proofs) != 1 || groupCheck.Proofs[0].SHA256 != check.SHA256 {
		t.Fatal("actual group proof missing", groupCheck, e)
	}
	groupReceipt, e := f.svc.ApplyStoryMethodGroup(ctx, f.scope, StoryMethodGroupRequestV1{Action: groupAction, Kind: "accept-group", CheckerDigest: groupCheck.Digest, Reason: "已核对本组实际人物方向，允许选择原稿中的一镜样片"})
	if e != nil || groupReceipt.State != "applied" {
		t.Fatal(groupReceipt, e)
	}
	readGroup, e := f.a.Repo.StoryMethodGroupReceipt(ctx, f.scope, in.InvocationID, groupAction.MessageID)
	if e != nil || !reflect.DeepEqual(groupReceipt, readGroup) {
		t.Fatal("group confirmation GET changed", e)
	}
	verifyStorySampleChoice(t, f, in.InvocationID)
	if calls.Load() != 1 {
		t.Fatal("group confirmation or sample choice generated another candidate")
	}
}
