package harness

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func interviewCoverReviewRejectionCause(cause error) *RuntimeError {
	if errors.Is(cause, context.Canceled) || errors.Is(cause, context.DeadlineExceeded) {
		return nil
	}
	var combined interface{ Unwrap() []error }
	if errors.As(cause, &combined) {
		return nil
	}
	var re *RuntimeError
	if errors.As(cause, &re) && re.Code == "INTERVIEW_COVER_CHANGED" {
		return re
	}
	var de *domain.Error
	if errors.As(cause, &de) {
		switch de.Code {
		case "interview_source_changed", "interview_method_changed", "interview_method_stopped", "interview_cover_changed", "revision_conflict":
			return &RuntimeError{Code: de.Code, Message: de.Message}
		}
	}
	return nil
}

func scanInterviewCoverReviewRejection(row pgx.Row) (out InterviewCoverReviewReceiptV1, e error) {
	var operation, inv, canonical, hash string
	var raw []byte
	var at time.Time
	if e = row.Scan(&operation, &inv, &canonical, &hash, &raw, &at); e != nil {
		return
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "interview-cover-review-receipt" || out.State != "rejected" || out.Request == nil || out.Request.validate() != nil || out.OperationID != operation || out.InvocationID != inv || out.Scope != out.Request.Plan.Scope || out.Request.Plan.Request.OperationID != operation || out.Request.Plan.Request.InvocationID != inv || out.CanonicalRequest != canonical || out.RequestHash != hash || imageHash([]byte(canonical)) != hash || canonical != string(marshal(*out.Request)) || out.RecordedAt == nil || !out.RecordedAt.Equal(at) || out.Revision != 0 || out.Message == "" {
		return out, invocationError("INTERVIEW_RECORD_UNVERIFIABLE", "原封面核对拒绝回执无法核验")
	}
	if interviewCoverReviewRejectionCause(invocationError(out.Code, out.Message)) == nil && interviewCoverReviewRejectionCause(domain.E(out.Code, out.Message)) == nil {
		return out, invocationError("INTERVIEW_RECORD_UNVERIFIABLE", "原封面核对拒绝原因无法核验")
	}
	return
}

func (s *InterviewLocal) ReviewCover(ctx context.Context, scope Scope, in InterviewCoverReviewRequestV1) (InterviewCoverReviewReceiptV1, error) {
	out, e := s.reviewCover(ctx, scope, in)
	if e == nil {
		return out, nil
	}
	return s.rejectCoverReview(ctx, scope, in, e)
}

func (s *InterviewLocal) rejectCoverReview(ctx context.Context, scope Scope, in InterviewCoverReviewRequestV1, cause error) (out InterviewCoverReviewReceiptV1, e error) {
	reason := interviewCoverReviewRejectionCause(cause)
	if reason == nil {
		return out, cause
	}
	if e = in.validate(); e != nil {
		return
	}
	q := in.Plan.Request
	if in.Plan.Scope != interviewCoverScope(scope) || q.BranchID != scope.BranchID {
		return out, pgx.ErrNoRows
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "production:"+q.InvocationID); e != nil {
		return
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "interview-cover-review:"+q.OperationID); e != nil {
		return
	}
	if e = lockTextRevisionAuthority(ctx, tx, scope); e != nil {
		return
	}
	if e = interviewCoverReadAuthority(ctx, tx, scope, q.InvocationID); e != nil {
		return
	}
	c := string(marshal(in))
	h := imageHash([]byte(c))
	for _, table := range []string{"interview_method_cover_reviews", "interview_method_cover_review_rejections"} {
		row := tx.QueryRow(ctx, `SELECT `+interviewCoverReviewColumns+` FROM `+table+` WHERE operation_id=$1`, q.OperationID)
		var prior InterviewCoverReviewReceiptV1
		if table == "interview_method_cover_reviews" {
			prior, e = scanInterviewCoverReview(row)
		} else {
			prior, e = scanInterviewCoverReviewRejection(row)
		}
		if e == nil {
			if prior.Scope != in.Plan.Scope || prior.InvocationID != q.InvocationID || prior.CanonicalRequest != c || prior.RequestHash != h {
				return out, invocationError("IDEMPOTENCY_CONFLICT", "原封面核对身份不能替换完整请求")
			}
			return prior, tx.Commit(ctx)
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return out, e
		}
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return
	}
	at = at.UTC()
	out = InterviewCoverReviewReceiptV1{SchemaVersion: 1, Kind: "interview-cover-review-receipt", State: "rejected", Scope: in.Plan.Scope, InvocationID: q.InvocationID, OperationID: q.OperationID, Request: &in, CanonicalRequest: c, RequestHash: h, RecordedAt: &at, Code: reason.Code, Message: reason.Message}
	if _, e = tx.Exec(ctx, `INSERT INTO interview_method_cover_review_rejections(operation_id,invocation_id,canonical_request,request_hash,receipt,recorded_at)VALUES($1,$2,$3,$4,$5,$6)`, q.OperationID, q.InvocationID, c, h, marshal(out), at); e != nil {
		return
	}
	return out, tx.Commit(ctx)
}
