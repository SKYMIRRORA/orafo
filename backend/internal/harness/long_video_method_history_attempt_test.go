package harness

import (
	"orafo/internal/domain"
	"reflect"
	"testing"
)

func TestLongVideoHistoryOriginalAttemptUncertaintyPrecedesRunState(t *testing.T) {
	v := newLongVideoFixture(t)
	f, ctx := v.f, v.ctx
	preview, e := f.a.Repo.PreviewLongVideoMethodInvocation(ctx, f.scope, v.input, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	admission, e := f.a.Repo.CreateLongVideoMethodInvocation(ctx, f.scope, CreateLongVideoMethodInvocationV1{Request: v.input, ExpectedPreviewDigest: preview.Digest}, f.a.Gateway)
	if e != nil || admission.State != "accepted" {
		t.Fatal(e, admission)
	}
	before, e := f.a.Repo.LongVideoMethodHistoryRecords(ctx, f.scope, v.input.InvocationID)
	if e != nil || before.Item.HasUnresolved || before.Item.ModelState != Queued {
		t.Fatal("unexpected original admission state", before, e)
	}
	op := domain.ID()
	if _, e = f.s.Pool.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render) VALUES($1,$2,1,'dispatching','{}','{}')`, op, preview.RunID); e != nil {
		t.Fatal(e)
	}
	for _, status := range []string{"dispatching", "accepted_pending", "unknown_outcome", "failed"} {
		if _, e = f.s.Pool.Exec(ctx, `UPDATE runtime_attempts SET status=$2 WHERE operation_id=$1`, op, status); e != nil {
			t.Fatal(e)
		}
		records, err := f.a.Repo.LongVideoMethodHistoryRecords(ctx, f.scope, v.input.InvocationID)
		if err != nil {
			t.Fatal(err)
		}
		summary, err := f.a.Repo.LongVideoMethodHistorySummary(ctx, f.scope, v.input.InvocationID)
		if err != nil {
			t.Fatal(err)
		}
		page, err := f.a.Repo.LongVideoMethodHistory(ctx, f.scope, "", 20)
		if err != nil || len(page.Items) != 1 {
			t.Fatal(err, page)
		}
		want := status != "failed"
		if records.Item.HasUnresolved != want || summary.Item.HasUnresolved != want || page.Items[0].HasUnresolved != want || records.Item.ModelState != Queued {
			t.Fatal("GET hid unresolved original attempt or advanced Run", status, records, summary, page)
		}
		if !reflect.DeepEqual(before.Records, records.Records) || before.RecordsDigest != records.RecordsDigest || v.calls.Load() != 0 {
			t.Fatal("attempt lookup replaced original receipt or invoked model")
		}
		longVideoWire(t, "history-attempt-"+status, records)
	}
}
