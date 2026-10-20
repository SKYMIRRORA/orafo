package data

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Only deterministic editorial conflicts produce a terminal rejection. Storage,
// timeout, authorization and unknown outcomes keep the original request pending.
func longVideoPackageRejectionCause(cause error) *domain.Error {
	var combined interface{ Unwrap() []error }
	if errors.As(cause, &combined) {
		return nil
	}
	if errors.Is(cause, context.Canceled) || errors.Is(cause, context.DeadlineExceeded) {
		return nil
	}
	var e *domain.Error
	if !errors.As(cause, &e) {
		return nil
	}
	switch e.Code {
	case "long_video_package_changed", "long_video_package_incomplete", "long_video_source_changed", "long_video_method_changed", "long_video_method_stopped", "delivery_review_required", "revision_conflict":
		return e
	default:
		return nil
	}
}

const longVideoPackageRejectionColumns = `operation_id::text,invocation_id,canonical_request,request_hash,receipt,recorded_at`

func scanLongVideoPackageRejection(row pgx.Row) (out LongVideoPackageReceiptV1, e error) {
	var operation, invocation, canonical, hash string
	var raw []byte
	var at time.Time
	if e = row.Scan(&operation, &invocation, &canonical, &hash, &raw, &at); e != nil {
		return
	}
	var plan LongVideoPackagePlanV1
	if json.Unmarshal(raw, &out) != nil || json.Unmarshal([]byte(canonical), &plan) != nil || out.Plan == nil || !sameTextRevisionJSON(marshalJSON(out.Plan), marshalJSON(plan)) {
		return out, domain.E("long_video_record_unverifiable", "原交付拒绝回执的完整请求无法核对")
	}
	out.Plan = &plan
	if out.SchemaVersion != 1 || out.Kind != "long-video-fixed-package-receipt" || out.State != "rejected" || out.OperationID != operation || out.InvocationID != invocation || plan.Validate() != nil || plan.Request.OperationID != operation || plan.Request.InvocationID != invocation || out.Scope != plan.Scope || out.CanonicalRequest != canonical || out.RequestHash != hash || Hash(canonical) != hash || canonical != string(marshalJSON(plan)) || out.AssetID != "" || out.TakeID != "" || out.Revision != 0 || out.Result != nil || out.RecordedAt == nil || !out.RecordedAt.Equal(at) || longVideoPackageRejectionCause(domain.E(out.Code, out.Message)) == nil || out.Message == "" {
		return out, domain.E("long_video_record_unverifiable", "原交付拒绝回执无法核对")
	}
	return
}

func (s *Store) RejectLongVideoPackage(ctx context.Context, p Principal, project string, plan LongVideoPackagePlanV1, cause error) (out LongVideoPackageReceiptV1, err error) {
	if ctx.Err() != nil {
		return out, ctx.Err()
	}
	reason := longVideoPackageRejectionCause(cause)
	if reason == nil {
		return out, cause
	}
	if err = plan.Validate(); err != nil {
		return
	}
	q := plan.Request
	if plan.Scope != longVideoScope(p, project, q.BranchID) {
		return out, domain.E("forbidden", "原固定包范围不同")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return
	}
	defer tx.Rollback(ctx)
	// The same original parent/project locks serialize rejection with publication.
	// A stale source is allowed here solely to preserve its explicit rejection.
	if _, _, err = longVideoRecordWithSourceTx(ctx, tx, p, project, q.BranchID, q.InvocationID, true, false); err != nil {
		return
	}
	canonical := string(marshalJSON(plan))
	applied, e := scanLongVideoPackage(tx.QueryRow(ctx, `SELECT `+longVideoPackageColumns+` FROM long_video_method_packages WHERE invocation_id=$1`, q.InvocationID))
	if e == nil {
		if applied.Scope != plan.Scope || applied.OperationID != q.OperationID || applied.CanonicalRequest != canonical {
			return out, domain.E("idempotency_conflict", "原制作已有不同的固定交付包")
		}
		return applied, tx.Commit(ctx)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	previous, e := scanLongVideoPackageRejection(tx.QueryRow(ctx, `SELECT `+longVideoPackageRejectionColumns+` FROM long_video_method_package_rejections WHERE operation_id=$1`, q.OperationID))
	if e == nil {
		if previous.Scope != plan.Scope || previous.InvocationID != q.InvocationID || previous.CanonicalRequest != canonical {
			return out, domain.E("idempotency_conflict", "原交付拒绝身份不能替换请求")
		}
		return previous, tx.Commit(ctx)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	var at time.Time
	if err = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); err != nil {
		return
	}
	at = at.UTC()
	out = LongVideoPackageReceiptV1{SchemaVersion: 1, Kind: "long-video-fixed-package-receipt", State: "rejected", Scope: plan.Scope, InvocationID: q.InvocationID, OperationID: q.OperationID, Plan: &plan, CanonicalRequest: canonical, RequestHash: Hash(canonical), RecordedAt: &at, Code: reason.Code, Message: reason.Message}
	if _, err = tx.Exec(ctx, `INSERT INTO long_video_method_package_rejections(operation_id,invocation_id,canonical_request,request_hash,receipt,recorded_at) VALUES($1,$2,$3,$4,$5,$6)`, q.OperationID, q.InvocationID, canonical, out.RequestHash, marshalJSON(out), at); err != nil {
		return
	}
	return out, tx.Commit(ctx)
}
