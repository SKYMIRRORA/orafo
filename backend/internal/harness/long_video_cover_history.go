package harness

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

type LongVideoCoverReviewLookupV1 struct {
	SchemaVersion int                            `json:"schemaVersion"`
	Kind          string                         `json:"kind"`
	State         string                         `json:"state"`
	Scope         data.LongVideoMethodScopeV1    `json:"scope"`
	InvocationID  string                         `json:"invocationId"`
	OperationID   string                         `json:"operationId"`
	Receipt       *LongVideoCoverReviewReceiptV1 `json:"receipt,omitempty"`
}

func (s *LongVideoLocal) LookupCoverReview(ctx context.Context, scope Scope, inv, op string) (out LongVideoCoverReviewLookupV1, e error) {
	out = LongVideoCoverReviewLookupV1{SchemaVersion: 1, Kind: "long-video-cover-review-lookup", State: "not_found", Scope: longVideoCoverScope(scope), InvocationID: inv, OperationID: op}
	if s == nil || s.Repo == nil || !domain.ValidID(op) {
		return out, invocationError("LONG_VIDEO_COVER_INVALID", "原封面核对身份无效")
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return
	}
	defer tx.Rollback(ctx)
	if e = longVideoCoverReadAuthority(ctx, tx, scope, inv); e != nil {
		return
	}
	receipt, e := lookupLongVideoCoverReviewTx(ctx, tx, op)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if receipt.Scope != out.Scope || receipt.Request.Plan.Request.InvocationID != inv {
		return out, pgx.ErrNoRows
	}
	out.State = "found"
	out.Receipt = &receipt
	return out, tx.Commit(ctx)
}

type LongVideoCoverCollectionV1 struct {
	SchemaVersion int                             `json:"schemaVersion"`
	Kind          string                          `json:"kind"`
	Scope         data.LongVideoMethodScopeV1     `json:"scope"`
	InvocationID  string                          `json:"invocationId"`
	Covers        []LongVideoCoverReceiptV1       `json:"covers"`
	Reviews       []LongVideoCoverReviewReceiptV1 `json:"reviews"`
}

func (s *LongVideoLocal) Covers(ctx context.Context, scope Scope, inv string) (out LongVideoCoverCollectionV1, e error) {
	out = LongVideoCoverCollectionV1{SchemaVersion: 1, Kind: "long-video-cover-history", Scope: longVideoCoverScope(scope), InvocationID: inv, Covers: []LongVideoCoverReceiptV1{}, Reviews: []LongVideoCoverReviewReceiptV1{}}
	if s == nil || s.Repo == nil {
		return out, invocationError("LONG_VIDEO_COVER_UNAVAILABLE", "原封面服务不可用")
	}
	tx, e := s.Repo.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return
	}
	defer tx.Rollback(ctx)
	if e = longVideoCoverReadAuthority(ctx, tx, scope, inv); e != nil {
		return
	}
	rows, e := tx.Query(ctx, `SELECT `+longVideoCoverColumns+` FROM long_video_method_cover_jobs j WHERE j.invocation_id=$1 ORDER BY j.recorded_at,j.operation_id LIMIT 257`, inv)
	if e != nil {
		return
	}
	for rows.Next() {
		item, err := scanLongVideoCover(rows)
		if err != nil {
			rows.Close()
			return out, err
		}
		if item.Scope != out.Scope {
			rows.Close()
			return out, invocationError("LONG_VIDEO_RECORD_UNVERIFIABLE", "封面历史所属范围不同")
		}
		out.Covers = append(out.Covers, item)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return
	}
	if len(out.Covers) > 256 {
		return out, domain.E("long_video_history_limit", "原封面版本超过当前完整读取范围，未返回截断记录")
	}
	rows, e = tx.Query(ctx, `SELECT `+longVideoCoverReviewColumns+` FROM long_video_method_cover_reviews WHERE invocation_id=$1 ORDER BY recorded_at,operation_id LIMIT 257`, inv)
	if e != nil {
		return
	}
	for rows.Next() {
		item, err := scanLongVideoCoverReview(rows)
		if err != nil {
			rows.Close()
			return out, err
		}
		if item.Scope != out.Scope {
			rows.Close()
			return out, invocationError("LONG_VIDEO_RECORD_UNVERIFIABLE", "封面核对历史所属范围不同")
		}
		out.Reviews = append(out.Reviews, item)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return
	}
	if len(out.Reviews) > 256 {
		return out, domain.E("long_video_history_limit", "原封面核对超过当前完整读取范围，未返回截断记录")
	}
	return out, tx.Commit(ctx)
}
