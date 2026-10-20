package harness

import (
	"context"
	"errors"
	"orafo/internal/domain"
	"reflect"
	"sync"
	"testing"
)

func TestLongVideoCoverReviewRejectionOnlyConfirmedEditorialChanges(t *testing.T) {
	for _, cause := range []error{invocationError("LONG_VIDEO_COVER_CHANGED", "change"), domain.E("long_video_source_changed", "change")} {
		if longVideoCoverReviewRejectionCause(cause) == nil {
			t.Fatal("confirmed change omitted", cause)
		}
	}
	for _, cause := range []error{context.Canceled, context.DeadlineExceeded, errors.New("pg unavailable"), errors.Join(invocationError("LONG_VIDEO_COVER_CHANGED", "change"), errors.New("storage failed")), domain.E("forbidden", "no"), invocationError("LONG_VIDEO_RECORD_UNVERIFIABLE", "bad"), domain.E("long_video_cover_invalid", "bad input"), errors.Join(invocationError("LONG_VIDEO_COVER_CHANGED", "change"), context.DeadlineExceeded)} {
		if longVideoCoverReviewRejectionCause(cause) != nil {
			t.Fatal("unknown failure became rejection", cause)
		}
	}
}
func longVideoCoverRejectedAfterActualEdit(t *testing.T, v *longVideoFixture, local *LongVideoLocal, in LongVideoCoverReviewRequestV1) {
	t.Helper()
	ctx, f := v.ctx, v.f
	q := in.Plan.Request
	before, e := f.s.LongVideoMethodState(ctx, f.p, f.project.ID, f.scope.BranchID, q.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.Pool.Exec(ctx, `CREATE FUNCTION synthetic_long_video_review_reject_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'synthetic rejection insert failure'; END $$; CREATE TRIGGER synthetic_long_video_review_reject_fail BEFORE INSERT ON long_video_method_cover_review_rejections FOR EACH ROW EXECUTE FUNCTION synthetic_long_video_review_reject_fail()`); e != nil {
		t.Fatal(e)
	}
	if _, e = local.ReviewCover(ctx, f.scope, in); e == nil {
		t.Fatal("failed rejection insert became durable")
	}
	missing, e := local.LookupCoverReview(ctx, f.scope, q.InvocationID, q.OperationID)
	if e != nil || missing.State != "not_found" {
		t.Fatal("failed insert claimed known result", e, missing)
	}
	if _, e = f.s.Pool.Exec(ctx, `DROP TRIGGER synthetic_long_video_review_reject_fail ON long_video_method_cover_review_rejections; DROP FUNCTION synthetic_long_video_review_reject_fail()`); e != nil {
		t.Fatal(e)
	}
	var got [2]LongVideoCoverReviewReceiptV1
	var errs [2]error
	var wg sync.WaitGroup
	for i := range got {
		wg.Add(1)
		go func(i int) { defer wg.Done(); got[i], errs[i] = local.ReviewCover(ctx, f.scope, in) }(i)
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || got[0].State != "rejected" || got[0].Code != "LONG_VIDEO_COVER_CHANGED" || !reflect.DeepEqual(got[0], got[1]) {
		t.Fatal("concurrent rejection differs", errs, got)
	}
	readonly := *local
	readonly.Assets = nil
	readonly.Renderer = nil
	read, e := readonly.CoverReview(ctx, f.scope, q.InvocationID, q.OperationID)
	if e != nil || !reflect.DeepEqual(read, got[0]) {
		t.Fatal("recovery needs rendering or changed original", e)
	}
	again, e := readonly.ReviewCover(ctx, f.scope, in)
	if e != nil || !reflect.DeepEqual(again, got[0]) {
		t.Fatal("rejected operation tried producing again", e)
	}
	changed := in
	changed.Plan.MethodRevision++
	changed.Plan.Digest = longVideoCoverReviewDigest(changed.Plan)
	if _, e = local.ReviewCover(ctx, f.scope, changed); e == nil {
		t.Fatal("changed body reused rejected identity")
	}
	after, e := f.s.LongVideoMethodState(ctx, f.p, f.project.ID, f.scope.BranchID, q.InvocationID)
	if e != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("rejection changed method state", e)
	}
	var applied int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM long_video_method_cover_reviews WHERE operation_id=$1`, q.OperationID).Scan(&applied); e != nil || applied != 0 {
		t.Fatal("rejected became approval", e)
	}
	longVideoWire(t, "cover-review-rejected-"+q.OperationID, got[0])
}
