package harness

import (
	"context"
	"orafo/internal/domain"
	"reflect"
	"testing"
)

func seriesControlTest(t *testing.T, f *promptFixture, parent, kind, run string) SeriesControlReceiptV1 {
	t.Helper()
	ctx := context.Background()
	v, e := f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, parent)
	if e != nil {
		t.Fatal(e)
	}
	in := SeriesControlV1{SchemaVersion: 1, InvocationID: parent, OperationID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: v.Revision, MasterDigest: v.Plan.MasterDigest, Kind: kind, Reason: "作者明确执行此操作，保留原记录", RunID: run}
	out, e := f.a.Repo.ControlSeriesAdaptation(ctx, f.scope, in)
	if e != nil || out.State != "applied" {
		t.Fatal(kind, out, e)
	}
	get, e := f.a.Repo.SeriesControlReceipt(ctx, f.scope, parent, in.OperationID)
	if e != nil || !reflect.DeepEqual(out, get) {
		t.Fatal("control exact GET", e)
	}
	replay, e := f.a.Repo.ControlSeriesAdaptation(ctx, f.scope, in)
	if e != nil || !reflect.DeepEqual(replay, out) {
		t.Fatal("control same ID", e)
	}
	return out
}
func TestSeriesAdaptationPGPauseResumeAndEndedAfterRevocationNoDispatch(t *testing.T) {
	f, v := seriesAdmittedFixture(t)
	ctx := context.Background()
	seriesControlTest(t, f, v.InvocationID, "pause", "")
	seriesControlTest(t, f, v.InvocationID, "resume", "")
	end := seriesControlTest(t, f, v.InvocationID, "end", "")
	if end.Control != "ending" {
		t.Fatal("end admission pretended settled")
	}
	if _, e := f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || !tick.Done || len(tick.Dispatch) != 0 {
		t.Fatal("known empty ending cannot settle after role downgrade", tick, e)
	}
	get, e := f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || get.Control != "ended" || get.RunState != Cancelled {
		t.Fatal(get, e)
	}
	var requests int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts`).Scan(&requests); e != nil || requests != 0 || f.calls.Load() != 0 {
		t.Fatal("control dispatched provider", e)
	}
}
