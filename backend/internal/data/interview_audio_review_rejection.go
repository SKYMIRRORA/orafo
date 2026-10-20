package data

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Only known editorial conflicts are terminal. A failed verifier, authority
// check, storage request or cancelled context must remain an unknown outcome.
func interviewAudioReviewRejectionCause(cause error) *domain.Error {
	if errors.Is(cause, context.Canceled) || errors.Is(cause, context.DeadlineExceeded) {
		return nil
	}
	var combined interface{ Unwrap() []error }
	if errors.As(cause, &combined) {
		return nil
	}
	var e *domain.Error
	if !errors.As(cause, &e) {
		return nil
	}
	switch e.Code {
	case "interview_audio_changed", "interview_source_changed", "interview_method_changed", "interview_method_stopped", "revision_conflict":
		return e
	}
	return nil
}

func scanInterviewAudioReviewRejection(row pgx.Row) (out InterviewAudioReviewReceiptV1, e error) {
	var operation, inv, actor, canonical, hash string
	var raw []byte
	var at time.Time
	if e = row.Scan(&operation, &inv, &actor, &canonical, &hash, &raw, &at); e != nil {
		return
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "interview-audio-review-receipt" || out.State != "rejected" || out.OperationID != operation || out.InvocationID != inv || out.Scope.ActorID != actor || out.Request == nil || validateInterviewAudioReview(*out.Request) != nil || out.Request.Plan.Scope != out.Scope || out.Request.Plan.Request.OperationID != operation || out.Request.Plan.Request.InvocationID != inv || out.CanonicalRequest != canonical || out.RequestHash != hash || out.Revision != 0 || out.RecordedAt == nil || !out.RecordedAt.Equal(at) || out.Message == "" || interviewAudioReviewRejectionCause(domain.E(out.Code, out.Message)) == nil {
		return out, domain.E("interview_record_unverifiable", "原声音核对拒绝回执无法核验")
	}
	c, h := interviewAudioReviewCanonical(*out.Request)
	if c != canonical || h != hash {
		return out, domain.E("interview_record_unverifiable", "原声音核对拒绝回执的完整请求不同")
	}
	return
}

func (s *Store) ReviewInterviewAudio(ctx context.Context, p Principal, project string, in InterviewAudioReviewRequestV1, compiler InterviewMethodAudioCompiler) (InterviewAudioReviewReceiptV1, error) {
	out, e := s.reviewInterviewAudio(ctx, p, project, in, compiler)
	if e == nil {
		return out, nil
	}
	return s.rejectInterviewAudioReview(ctx, p, project, in, e)
}

func (s *Store) rejectInterviewAudioReview(ctx context.Context, p Principal, project string, in InterviewAudioReviewRequestV1, cause error) (out InterviewAudioReviewReceiptV1, e error) {
	reason := interviewAudioReviewRejectionCause(cause)
	if reason == nil {
		return out, cause
	}
	if e = validateInterviewAudioReview(in); e != nil {
		return
	}
	q := in.Plan.Request
	if in.Plan.Scope != interviewScope(p, project, q.BranchID) {
		return out, domain.E("scope_mismatch", "原声音核对不属于当前作者和项目")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = interviewParentLock(ctx, tx, q.InvocationID); e != nil {
		return
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "interview-review:"+q.OperationID); e != nil {
		return
	}
	// The original write authority is still required, while the old source is
	// allowed solely to record why this complete declaration was not applied.
	if _, _, e = interviewRecordWithSourceTx(ctx, tx, p, project, q.BranchID, q.InvocationID, true, false); e != nil {
		return
	}
	c, h := interviewAudioReviewCanonical(in)
	for _, table := range []string{"interview_method_audio_reviews", "interview_method_audio_review_rejections"} {
		row := tx.QueryRow(ctx, `SELECT `+interviewAudioReviewColumns+` FROM `+table+` WHERE operation_id=$1`, q.OperationID)
		var prior InterviewAudioReviewReceiptV1
		if table == "interview_method_audio_reviews" {
			prior, e = scanInterviewAudioReview(row)
		} else {
			prior, e = scanInterviewAudioReviewRejection(row)
		}
		if e == nil {
			if prior.Scope != in.Plan.Scope || prior.InvocationID != q.InvocationID || prior.CanonicalRequest != c || prior.RequestHash != h {
				return out, domain.E("idempotency_conflict", "原声音核对身份不能替换完整请求")
			}
			return prior, tx.Commit(ctx)
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return out, e
		}
	}
	at, e := interviewActionTime(ctx, tx)
	if e != nil {
		return out, e
	}
	out = InterviewAudioReviewReceiptV1{SchemaVersion: 1, Kind: "interview-audio-review-receipt", State: "rejected", Scope: in.Plan.Scope, InvocationID: q.InvocationID, OperationID: q.OperationID, Request: &in, CanonicalRequest: c, RequestHash: h, Code: reason.Code, Message: reason.Message, RecordedAt: at}
	if _, e = tx.Exec(ctx, `INSERT INTO interview_method_audio_review_rejections(operation_id,invocation_id,actor_id,canonical_request,request_hash,receipt,recorded_at)VALUES($1,$2,$3,$4,$5,$6,$7)`, q.OperationID, q.InvocationID, p.UserID, c, h, marshalJSON(out), at); e != nil {
		return
	}
	return out, tx.Commit(ctx)
}
