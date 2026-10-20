package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"time"
)

func longVideoCoverReviewRejectionCause(cause error) *RuntimeError {
	var combined interface{ Unwrap() []error }
	if errors.As(cause, &combined) {
		return nil
	}
	if errors.Is(cause, context.Canceled) || errors.Is(cause, context.DeadlineExceeded) {
		return nil
	}
	var re *RuntimeError
	if errors.As(cause, &re) && re.Code == "LONG_VIDEO_COVER_CHANGED" {
		return re
	}
	var de *domain.Error
	if errors.As(cause, &de) {
		switch de.Code {
		case "long_video_source_changed", "long_video_method_changed", "long_video_method_stopped", "long_video_cover_changed", "revision_conflict":
			return &RuntimeError{Code: de.Code, Message: de.Message}
		}
	}
	return nil
}

const longVideoCoverReviewRejectionColumns = `operation_id::text,invocation_id,canonical_request,request_hash,receipt,recorded_at`

func scanLongVideoCoverReviewRejection(row pgx.Row) (out LongVideoCoverReviewReceiptV1, e error) {
	var op, inv, c, h string
	var raw []byte
	var at time.Time
	if e = row.Scan(&op, &inv, &c, &h, &raw, &at); e != nil {
		return
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "long-video-cover-review" || out.State != "rejected" || out.Request.Validate() != nil || out.Request.Plan.Request.OperationID != op || out.Request.Plan.Request.InvocationID != inv || out.Scope != out.Request.Plan.Scope || out.Revision != 0 || !out.RecordedAt.Equal(at) || out.CanonicalRequest != c || out.RequestHash != h || imageHash([]byte(c)) != h || c != string(marshal(out.Request)) || out.Message == "" {
		return out, invocationError("LONG_VIDEO_RECORD_UNVERIFIABLE", "原封面核对拒绝回执无法核验")
	}
	if longVideoCoverReviewRejectionCause(invocationError(out.Code, out.Message)) == nil && longVideoCoverReviewRejectionCause(domain.E(out.Code, out.Message)) == nil {
		return out, invocationError("LONG_VIDEO_RECORD_UNVERIFIABLE", "原封面核对拒绝原因无法核验")
	}
	return
}

// A rejection preserves the original declaration; it is never visual approval.
func (s *LongVideoLocal) ReviewCover(ctx context.Context, scope Scope, in LongVideoCoverReviewRequestV1) (LongVideoCoverReviewReceiptV1, error) {
	out, e := s.reviewCover(ctx, scope, in)
	if e == nil {
		return out, nil
	}
	return s.rejectCoverReview(ctx, scope, in, e)
}
func (s *LongVideoLocal) rejectCoverReview(ctx context.Context, scope Scope, in LongVideoCoverReviewRequestV1, cause error) (out LongVideoCoverReviewReceiptV1, e error) {
	if ctx.Err() != nil {
		return out, ctx.Err()
	}
	reason := longVideoCoverReviewRejectionCause(cause)
	if reason == nil {
		return out, cause
	}
	if e = in.Validate(); e != nil {
		return
	}
	q := in.Plan.Request
	if in.Plan.Scope != longVideoCoverScope(scope) || q.BranchID != scope.BranchID {
		return out, pgx.ErrNoRows
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return
	}
	defer tx.Rollback(ctx)
	for _, key := range []string{"production:" + q.InvocationID, "long-video-cover-review:" + q.OperationID} {
		if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, key); e != nil {
			return
		}
	}
	if e = lockTextRevisionAuthority(ctx, tx, scope); e != nil {
		return
	}
	if e = longVideoCoverReadAuthority(ctx, tx, scope, q.InvocationID); e != nil {
		return
	}
	c := string(marshal(in))
	h := imageHash([]byte(c))
	prior, e := scanLongVideoCoverReview(tx.QueryRow(ctx, `SELECT `+longVideoCoverReviewColumns+` FROM long_video_method_cover_reviews WHERE operation_id=$1`, q.OperationID))
	if errors.Is(e, pgx.ErrNoRows) {
		prior, e = scanLongVideoCoverReviewRejection(tx.QueryRow(ctx, `SELECT `+longVideoCoverReviewRejectionColumns+` FROM long_video_method_cover_review_rejections WHERE operation_id=$1`, q.OperationID))
	}
	if e == nil {
		if prior.Scope != in.Plan.Scope || prior.Request.Plan.Request.InvocationID != q.InvocationID || prior.CanonicalRequest != c || prior.RequestHash != h {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原封面核对身份不能替换完整请求")
		}
		return prior, tx.Commit(ctx)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return
	}
	at = at.UTC()
	out = LongVideoCoverReviewReceiptV1{SchemaVersion: 1, Kind: "long-video-cover-review", State: "rejected", Request: in, Scope: in.Plan.Scope, CanonicalRequest: c, RequestHash: h, RecordedAt: at, Code: reason.Code, Message: reason.Message}
	if _, e = tx.Exec(ctx, `INSERT INTO long_video_method_cover_review_rejections(operation_id,invocation_id,canonical_request,request_hash,receipt,recorded_at)VALUES($1,$2,$3,$4,$5,$6)`, q.OperationID, q.InvocationID, c, h, marshal(out), at); e != nil {
		return
	}
	return out, tx.Commit(ctx)
}

func lookupLongVideoCoverReviewTx(ctx context.Context, tx pgx.Tx, op string) (LongVideoCoverReviewReceiptV1, error) {
	out, e := scanLongVideoCoverReview(tx.QueryRow(ctx, `SELECT `+longVideoCoverReviewColumns+` FROM long_video_method_cover_reviews WHERE operation_id=$1`, op))
	if errors.Is(e, pgx.ErrNoRows) {
		return scanLongVideoCoverReviewRejection(tx.QueryRow(ctx, `SELECT `+longVideoCoverReviewRejectionColumns+` FROM long_video_method_cover_review_rejections WHERE operation_id=$1`, op))
	}
	return out, e
}
