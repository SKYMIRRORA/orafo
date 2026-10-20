package harness

import (
	"context"
	"orafo/internal/domain"
	"reflect"
	"testing"
)

func storyCurrentMediaAction(t *testing.T, f *promptFixture, id string) domain.StoryMethodActionIdentityV1 {
	t.Helper()
	v, e := f.a.Repo.StoryMethodInvocation(context.Background(), f.scope, id)
	if e != nil {
		t.Fatal(e)
	}
	g, i := v.Groups[1], v.Groups[1].Items[0]
	return domain.StoryMethodActionIdentityV1{SchemaVersion: 1, InvocationID: id, MessageID: domain.ID(), BranchID: f.scope.BranchID, GroupID: g.ID, ItemID: i.ID, ExpectedInvocationRevision: v.Revision, ExpectedGroupRevision: g.Revision, ExpectedItemRevision: i.Revision, Generation: i.Generation, SourceDigest: v.SourceDigest}
}
func storyAdmitMediaFixture(t *testing.T) (*promptFixture, StoryMethodInvocationRequestV1, StoryMethodMediaReceiptV1) {
	t.Helper()
	f, in, r := storyDirectionReadyFixture(t)
	ctx := context.Background()
	p, e := f.svc.PreviewStoryMethodMedia(ctx, f.scope, r)
	if e != nil {
		t.Fatal(e)
	}
	a, e := f.svc.CreateStoryMethodMedia(ctx, f.scope, CreateStoryMethodMediaV1{Request: r, ExpectedPreviewDigest: p.Digest})
	if e != nil || a.State != "applied" {
		t.Fatal(a, e)
	}
	return f, in, a
}
func TestStoryMethodPGPauseResumeRetainsOriginalRunAndOperation(t *testing.T) {
	f, in, admitted := storyAdmitMediaFixture(t)
	ctx := context.Background()
	id := admitted.Preview.RunID
	original, e := f.a.Repo.Get(ctx, id)
	if e != nil {
		t.Fatal(e)
	}
	pause := StoryMethodControlV1{Action: storyCurrentMediaAction(t, f, in.InvocationID), RunID: id, Kind: "pause", Reason: "先核对原稿再继续"}
	paused, e := f.svc.ControlStoryMethodItem(ctx, f.scope, pause)
	if e != nil || paused.State != "applied" {
		t.Fatal(paused, e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 0 {
		t.Fatal("paused original dispatched", tick, e)
	}
	resume := StoryMethodControlV1{Action: storyCurrentMediaAction(t, f, in.InvocationID), RunID: id, Kind: "resume", Reason: "继续原任务，保持原输入"}
	resumed, e := f.svc.ControlStoryMethodItem(ctx, f.scope, resume)
	if e != nil || resumed.State != "applied" || resumed.Generation != 1 {
		t.Fatal(resumed, e)
	}
	current, e := f.a.Repo.Get(ctx, id)
	if e != nil || current.ID != original.ID || !reflect.DeepEqual(current.ProductionDomain, original.ProductionDomain) || !reflect.DeepEqual(current.StoryMethodMedia, original.StoryMethodMedia) || current.Control != "" || current.State != Queued {
		t.Fatal("resume changed original input", e)
	}
	got, e := f.a.Repo.StoryMethodControlReceipt(ctx, f.scope, in.InvocationID, pause.Action.MessageID)
	if e != nil || !reflect.DeepEqual(got, paused) {
		t.Fatal("GET changed historical pause", e)
	}
	replay, e := f.svc.ControlStoryMethodItem(ctx, f.scope, resume)
	if e != nil || !reflect.DeepEqual(replay, resumed) {
		t.Fatal("resume replay changed", e)
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 || tick.Dispatch[0].RunID != id || tick.Dispatch[0].Domain.OperationID != admitted.Preview.OperationID {
		t.Fatal("resume did not use original Creative dispatch", tick, e)
	}
	var starts, attempts int
	if e = f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_outbox WHERE run_id=$1 AND kind='start'),(SELECT count(*) FROM runtime_attempts WHERE run_id=$1)`, id).Scan(&starts, &attempts); e != nil || starts != 0 || attempts != 0 || f.calls.Load() != 0 {
		t.Fatal("controls made new provider/scheduler call", starts, attempts, e)
	}
}
func TestStoryMethodPGKnownFailureRedoChangesOnlySelectedItemGeneration(t *testing.T) {
	f, in, admitted := storyAdmitMediaFixture(t)
	ctx := context.Background()
	id := admitted.Preview.RunID
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	if _, e = f.a.SetState(ctx, StateChange{RunID: id, State: Failed, Reason: "synthetic known failure before dispatch"}); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	before, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	old, e := f.a.Repo.Get(ctx, id)
	if e != nil {
		t.Fatal(e)
	}
	redo := StoryMethodControlV1{Action: storyCurrentMediaAction(t, f, in.InvocationID), RunID: id, Kind: "redo-item", Reason: "仅重做当前人物方向，保留已确认的剧本"}
	receipt, e := f.svc.ControlStoryMethodItem(ctx, f.scope, redo)
	if e != nil || receipt.State != "applied" || receipt.Generation != 2 || receipt.ItemState != "waiting_input" {
		t.Fatal(receipt, e)
	}
	after, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	item := after.Groups[1].Items[0]
	if item.Generation != 2 || item.RunID != nil || item.State != "waiting_input" || !reflect.DeepEqual(before.Groups[0], after.Groups[0]) || !reflect.DeepEqual(before.Groups[2:], after.Groups[2:]) || before.SourceDigest != after.SourceDigest {
		t.Fatal("redo changed accepted upstream/siblings or auto-created Run")
	}
	current, e := f.a.Repo.Get(ctx, id)
	if e != nil || !reflect.DeepEqual(current, old) {
		t.Fatal("redo changed old Run", e)
	}
	if e = f.a.ProductionChildFailed(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	same, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || !reflect.DeepEqual(same, after) {
		t.Fatal("late callback reopened replaced generation", e)
	}
	replay, e := f.svc.ControlStoryMethodItem(ctx, f.scope, redo)
	if e != nil || !reflect.DeepEqual(replay, receipt) {
		t.Fatal("redo replay advanced another generation", e)
	}
	stale := redo
	stale.Action.MessageID = domain.ID()
	rejected, e := f.svc.ControlStoryMethodItem(ctx, f.scope, stale)
	if e != nil || rejected.State != "rejected" {
		t.Fatal("stale tab must retain durable rejection", rejected, e)
	}
	if f.calls.Load() != 0 {
		t.Fatal("redo automatically dispatched")
	}
}
func TestStoryMethodPGCancelledUnknownBlocksResumeAndRedo(t *testing.T) {
	f, in, admitted := storyAdmitMediaFixture(t)
	ctx := context.Background()
	id := admitted.Preview.RunID
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	// Explicit persisted in-flight fixture, not a claim of a cancelled provider.
	if _, e = f.s.Pool.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render) VALUES($1,$2,1,'accepted_pending','{}','{}')`, domain.ID(), id); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.SetState(ctx, StateChange{RunID: id, State: Cancelled, Reason: "local cancellation; external unresolved"}); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	before, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || before.Groups[1].Items[0].State != "unknown" {
		t.Fatal(before, e)
	}
	for _, kind := range []string{"resume", "redo-item"} {
		request := StoryMethodControlV1{Action: storyCurrentMediaAction(t, f, in.InvocationID), RunID: id, Kind: kind, Reason: "不可绕过原请求核对"}
		got, e := f.svc.ControlStoryMethodItem(ctx, f.scope, request)
		if e != nil || got.State != "rejected" {
			t.Fatal(kind, got, e)
		}
		read, e := f.a.Repo.StoryMethodControlReceipt(ctx, f.scope, in.InvocationID, request.Action.MessageID)
		if e != nil || !reflect.DeepEqual(read, got) {
			t.Fatal("rejected recovery not exact", e)
		}
	}
	after, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || !reflect.DeepEqual(before, after) || f.calls.Load() != 0 {
		t.Fatal("unknown controls changed task", e)
	}
}
func TestStoryMethodPGCancelNeverDispatchedReleasesOnlyUnusedReservation(t *testing.T) {
	f, in, a := storyAdmitMediaFixture(t)
	ctx := context.Background()
	request := StoryMethodControlV1{Action: storyCurrentMediaAction(t, f, in.InvocationID), RunID: a.Preview.RunID, Kind: "cancel", Reason: "尚未开始，明确停止本项"}
	receipt, e := f.svc.ControlStoryMethodItem(ctx, f.scope, request)
	if e != nil || receipt.State != "applied" || receipt.ItemState != "cancelled" {
		t.Fatal(receipt, e)
	}
	run, e := f.a.Repo.Get(ctx, a.Preview.RunID)
	if e != nil || run.State != Cancelled {
		t.Fatal(run, e)
	}
	var state string
	var signals int
	if e = f.s.Pool.QueryRow(ctx, `SELECT state,(SELECT count(*) FROM runtime_outbox WHERE run_id=$2) FROM story_method_budget_allocations WHERE operation_id=$1`, a.Preview.OperationID, a.Preview.RunID).Scan(&state, &signals); e != nil || state != "confirmed_unused" || signals != 0 {
		t.Fatal("unstarted cancellation claimed external job or retained unused allocation", state, signals, e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 0 || f.calls.Load() != 0 {
		t.Fatal("cancel dispatched original", tick, e)
	}
}
