package harness

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"testing"
	"time"
)

func storyEndRequest(t *testing.T, f *promptFixture, parent string) StoryMethodEndingRequestV1 {
	t.Helper()
	v, e := f.a.Repo.StoryMethodInvocation(context.Background(), f.scope, parent)
	if e != nil {
		t.Fatal(e)
	}
	return StoryMethodEndingRequestV1{SchemaVersion: 1, MessageID: domain.ID(), BranchID: f.scope.BranchID, ExpectedInvocationRevision: v.Revision, Reason: "保留已有成果，结束本次制作"}
}
func TestStoryHistoryPGEndingReceiptAndUndispatchedSettlement(t *testing.T) {
	f, in, media := storyAdmitMediaFixture(t)
	ctx := context.Background()
	before, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	request := storyEndRequest(t, f, in.InvocationID)
	accepted, e := f.a.Repo.EndStoryMethod(ctx, f.scope, in.InvocationID, request)
	if e != nil || accepted.State != "accepted" {
		t.Fatal(accepted, e)
	}
	current, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || current.Lifecycle != "ending" || current.State == Cancelled || !reflect.DeepEqual(before.Groups, current.Groups) {
		t.Fatal("accepted is not ended or changed completed work", current, e)
	}
	got, e := f.a.Repo.StoryMethodEndingReceipt(ctx, f.scope, in.InvocationID, request.MessageID)
	if e != nil || !reflect.DeepEqual(got, accepted) {
		t.Fatal("GET full original ending", got, accepted, e)
	}
	replay, e := f.a.Repo.EndStoryMethod(ctx, f.scope, in.InvocationID, request)
	if e != nil || !reflect.DeepEqual(replay, accepted) {
		t.Fatal("end retry differs", e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || !tick.Done || len(tick.Dispatch) != 0 {
		t.Fatal(tick, e)
	}
	current, e = f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || current.Lifecycle != "ended" || current.State != Cancelled || !reflect.DeepEqual(before.Groups[0], current.Groups[0]) {
		t.Fatal("not safely ended", current, e)
	}
	var budget string
	if e = f.s.Pool.QueryRow(ctx, `SELECT state FROM story_method_budget_allocations WHERE operation_id=$1`, media.Preview.OperationID).Scan(&budget); e != nil || budget != "confirmed_unused" {
		t.Fatal(budget, e)
	}
	d := ProductionDispatch{TaskID: media.Request.Request.Action.ItemID, RunID: media.Preview.RunID, Generation: 1, ExecutionKind: "creative-run", Domain: &ProductionDomainDispatchV1{SchemaVersion: 1, Kind: "story-short-v1", InvocationID: in.InvocationID, OperationID: media.Preview.OperationID, ItemID: media.Request.Request.Action.ItemID}}
	if _, e = f.a.ProductionFinish(ctx, d); e != nil {
		t.Fatal(e)
	}
	if e = f.a.ProductionChildFailed(ctx, d); e != nil {
		t.Fatal(e)
	}
	same, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || !reflect.DeepEqual(same, current) || f.calls.Load() != 0 {
		t.Fatal("late callback reopened ending", e)
	}
	control := StoryMethodControlV1{Action: storyCurrentMediaAction(t, f, in.InvocationID), RunID: media.Preview.RunID, Kind: "redo-item", Reason: "不能重启已结束制作"}
	r, e := f.svc.ControlStoryMethodItem(ctx, f.scope, control)
	if e != nil || r.State != "rejected" {
		t.Fatal("ended allowed new generation", r, e)
	}
	original, e := f.a.Repo.StoryMethodMediaReceipt(ctx, f.scope, in.InvocationID, media.MessageID)
	if e != nil || !reflect.DeepEqual(original, media) {
		t.Fatal("end modified old admission", e)
	}
}
func TestStoryHistoryPGEndingUnknownAndActiveMustSettle(t *testing.T) {
	f, in, media := storyAdmitMediaFixture(t)
	ctx := context.Background()
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	op := domain.ID()
	if _, e = f.s.Pool.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render) VALUES($1,$2,1,'accepted_pending','{}','{}')`, op, media.Preview.RunID); e != nil {
		t.Fatal(e)
	}
	req := storyEndRequest(t, f, in.InvocationID)
	a, e := f.a.Repo.EndStoryMethod(ctx, f.scope, in.InvocationID, req)
	if e != nil || a.State != "accepted" {
		t.Fatal(a, e)
	}
	active, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID, ActiveRuns: []string{media.Preview.RunID}})
	if e != nil || active.Done || len(active.Dispatch) != 0 {
		t.Fatal(active, e)
	}
	// Even a local cancelled Run cannot erase an accepted external operation.
	if _, e = f.a.SetState(ctx, StateChange{RunID: media.Preview.RunID, State: Cancelled, Reason: "local stop only"}); e != nil {
		t.Fatal(e)
	}
	waiting, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || waiting.Done {
		t.Fatal(waiting, e)
	}
	v, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || v.Lifecycle != "ending" || v.Groups[1].Items[0].State != "unknown" {
		t.Fatal(v, e)
	}
	// Losing edit rights cannot turn an unresolved external request into an
	// ended parent, and it also cannot prevent later safe budget settlement.
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	waiting, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || waiting.Done || len(waiting.Dispatch) != 0 {
		t.Fatal("downgrade erased unknown outcome", waiting, e)
	}
	v, e = f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || v.Lifecycle != "ending" || v.Groups[1].Items[0].State != "unknown" {
		t.Fatal("downgrade reopened or ended original work", v, e)
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE runtime_attempts SET status='failed',result='{"outcome":"confirmed_failed","outputTokens":7,"usageCertainty":"known"}' WHERE operation_id=$1`, op); e != nil {
		t.Fatal(e)
	}
	final, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || !final.Done {
		t.Fatal(final, e)
	}
	var budget string
	var actual []byte
	if e = f.s.Pool.QueryRow(ctx, `SELECT state,actual FROM story_method_budget_allocations WHERE operation_id=$1`, media.Preview.OperationID).Scan(&budget, &actual); e != nil || budget != "consumed" {
		t.Fatal(budget, string(actual), e)
	}
	var count int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, media.Preview.RunID).Scan(&count); e != nil || count != 1 || f.calls.Load() != 0 {
		t.Fatal("ending replay dispatched", count, e)
	}
}
func TestStoryHistoryPGPageAndStableRecordIndex(t *testing.T) {
	f, in := storyMethodAcceptedFixture(t)
	ctx := context.Background()
	ids := []string{in.InvocationID}
	for n := 0; n < 3; n++ {
		v := in
		v.InvocationID = domain.ID()
		preview, e := f.a.Repo.PreviewStoryMethodInvocation(ctx, f.scope, v, f.a.Gateway)
		if e != nil {
			t.Fatal(e)
		}
		r, e := f.a.Repo.CreateStoryMethodInvocation(ctx, f.scope, CreateStoryMethodInvocationV1{Request: v, ExpectedPlanDigest: preview.PlanDigest}, f.a.Gateway)
		if e != nil || r.State != "accepted" {
			t.Fatal(r, e)
		}
		ids = append(ids, v.InvocationID)
	}
	if _, e := f.s.Pool.Exec(ctx, `UPDATE story_method_invocations SET created_at=$1`, time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC)); e != nil {
		t.Fatal(e)
	}
	page, e := f.a.Repo.StoryMethodHistory(ctx, f.scope, "", 2)
	if e != nil || len(page.Items) != 2 || page.NextCursor == "" {
		t.Fatal(page, e)
	}
	next, e := f.a.Repo.StoryMethodHistory(ctx, f.scope, page.NextCursor, 2)
	if e != nil || len(next.Items) != 2 || next.NextCursor != "" {
		t.Fatal(next, e)
	}
	seen := map[string]bool{}
	for _, v := range append(page.Items, next.Items...) {
		if seen[v.InvocationID] || v.SkillRef != in.SkillRef || v.Lifecycle != "open" || !v.IsOriginalActor {
			t.Fatal(v)
		}
		seen[v.InvocationID] = true
	}
	other := f.scope
	other.BranchID = domain.ID()
	if _, e = f.a.Repo.StoryMethodHistory(ctx, other, page.NextCursor, 2); e == nil {
		t.Fatal("cursor crossed branch")
	}
	records, e := f.a.Repo.StoryMethodRecords(ctx, f.scope, in.InvocationID, "", 0, 1)
	if e != nil || len(records.Records) != 1 || records.NextCursor == "" {
		t.Fatal(records, e)
	}
	rest, e := f.a.Repo.StoryMethodRecords(ctx, f.scope, in.InvocationID, records.NextCursor, records.Revision, 1)
	if e != nil || len(rest.Records) != 1 {
		t.Fatal(rest, e)
	}
	for _, v := range append(records.Records, rest.Records...) {
		if v.Kind != "source" && v.Kind != "admission" {
			t.Fatal(v)
		}
	}
	accepted, e := f.a.Repo.EndStoryMethod(ctx, f.scope, in.InvocationID, storyEndRequest(t, f, in.InvocationID))
	if e != nil || accepted.State != "accepted" {
		t.Fatal(accepted, e)
	}
	if _, e = f.a.Repo.StoryMethodRecords(ctx, f.scope, in.InvocationID, records.NextCursor, records.Revision, 1); e == nil {
		t.Fatal("mixed record versions")
	}
	current, e := f.a.Repo.StoryMethodRecords(ctx, f.scope, in.InvocationID, "", 0, 50)
	if e != nil || len(current.Records) != 3 || current.Revision <= records.Revision {
		t.Fatal(current, e)
	}
	b, _ := json.Marshal(page)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	if m["canonicalRequest"] != nil {
		t.Fatal("history leaked canonical")
	}
}

func TestStoryHistoryPGCurrentAuthorityAndOriginalActorProof(t *testing.T) {
	f, in := storyMethodAcceptedFixture(t)
	ctx := context.Background()
	if e := f.s.GrantTier(ctx, f.p.WorkspaceID, "yuhua"); e != nil {
		t.Fatal(e)
	}
	invitation, e := f.s.CreateInvitation(ctx, f.p, "viewer", 1)
	if e != nil {
		t.Fatal(e)
	}
	viewer, e := f.s.AcceptInvitation(ctx, domain.String(invitation, "token"), "story-viewer-"+domain.ID()[:8], "synthetic-viewer-password")
	if e != nil {
		t.Fatal(e)
	}
	sc := f.scope
	sc.ActorID = viewer.Principal.UserID
	page, e := f.a.Repo.StoryMethodHistory(ctx, sc, "", 20)
	if e != nil || len(page.Items) != 1 || page.Items[0].IsOriginalActor {
		t.Fatal(page, e)
	}
	projection, e := f.a.Repo.StoryMethodInvocation(ctx, sc, in.InvocationID)
	if e != nil || projection.Admission != nil {
		t.Fatal("foreign actor got proof", projection, e)
	}
	if _, e = f.a.Repo.StoryMethodRecords(ctx, sc, in.InvocationID, "", 0, 20); e == nil {
		t.Fatal("foreign actor got index")
	}
	req := storyEndRequest(t, f, in.InvocationID)
	if _, e = f.a.Repo.EndStoryMethod(ctx, sc, in.InvocationID, req); e == nil {
		t.Fatal("viewer ended another actor")
	}
	receipt, e := f.a.Repo.EndStoryMethod(ctx, f.scope, in.InvocationID, req)
	if e != nil || receipt.State != "accepted" {
		t.Fatal(receipt, e)
	}
	if _, e = f.a.Repo.StoryMethodEndingReceipt(ctx, sc, in.InvocationID, req.MessageID); e == nil {
		t.Fatal("foreign actor got ending proof")
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	got, e := f.a.Repo.StoryMethodEndingReceipt(ctx, f.scope, in.InvocationID, req.MessageID)
	if e != nil || !reflect.DeepEqual(got, receipt) {
		t.Fatal("downgrade lost original proof", e)
	}
	if _, e = f.a.Repo.EndStoryMethod(ctx, f.scope, in.InvocationID, req); e == nil {
		t.Fatal("viewer POST allowed")
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id IN($1,$2)`, f.p.UserID, sc.ActorID); e != nil {
		t.Fatal(e)
	}
	for _, scope := range []Scope{f.scope, sc} {
		if _, e = f.a.Repo.StoryMethodHistory(ctx, scope, "", 20); e == nil {
			t.Fatal("revoked history")
		}
		if _, e = f.a.Repo.StoryMethodRecords(ctx, scope, in.InvocationID, "", 0, 20); e == nil {
			t.Fatal("revoked index")
		}
		if _, e = f.a.Repo.StoryMethodEndingReceipt(ctx, scope, in.InvocationID, req.MessageID); e == nil {
			t.Fatal("revoked ending proof")
		}
	}
	// A durable authorized stop still drains without authoring new project data.
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || !tick.Done {
		t.Fatal("revocation prevented safe stop", tick, e)
	}
}
