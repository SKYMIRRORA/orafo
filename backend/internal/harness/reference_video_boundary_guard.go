package harness

import (
	"context"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
)

func lockReferenceBoundaryParent(ctx context.Context, tx pgx.Tx, scope Scope, in CreateReferenceVideoAnalysisV1) error {
	if in.Boundary == nil {
		return nil
	}
	parent, e := lockProduction(ctx, tx, in.Boundary.AnalysisID)
	if e != nil {
		return e
	}
	if referenceVideoScope(parent.Scope) != referenceVideoScope(scope) {
		return pgx.ErrNoRows
	}
	b, e := readReferenceVideoBinding(ctx, tx, scope, in.Boundary.AnalysisID)
	if e != nil {
		return e
	}
	if b.Admission.Boundary != nil {
		return referenceVideoError("REFERENCE_VIDEO_INVALID", "边界修订必须指向原算法分析，而非另一个子操作")
	}
	return nil
}
func validateReferenceBoundaryVersionTx(ctx context.Context, tx pgx.Tx, scope Scope, in CreateReferenceVideoAnalysisV1) (domain.ReferenceVideoReviewDocumentV1, error) {
	var review domain.ReferenceVideoReviewDocumentV1
	if in.Boundary == nil {
		return review, referenceVideoError("REFERENCE_VIDEO_INVALID", "人工边界请求缺失")
	}
	b, e := readReferenceVideoBinding(ctx, tx, scope, in.Boundary.AnalysisID)
	if e != nil {
		return review, e
	}
	var control string
	if e = tx.QueryRow(ctx, `SELECT control FROM production_plans WHERE id=$1`, in.Boundary.AnalysisID).Scan(&control); e != nil {
		return review, e
	}
	if control != "" {
		return review, referenceVideoError("REFERENCE_VIDEO_BLOCKED", "原分析已暂停或结束，保留历史不派生新取帧")
	}
	if b.Admission.Boundary != nil || string(marshal(in.Request)) != string(marshal(b.Admission.Request)) || in.ExpectedProfileDigest != b.Admission.ExpectedProfileDigest || string(marshal(in.Purpose)) != string(marshal(b.Admission.Purpose)) {
		return review, referenceVideoError("REFERENCE_VIDEO_INVALID", "重新取帧不能更换原来源、范围、目标或预算")
	}
	review, e = data.ReferenceVideoReviewTx(ctx, tx, in.Boundary.AnalysisID)
	if e != nil {
		return review, e
	}
	r := in.Boundary.Selection
	if r.AnalysisDigest != review.AnalysisDigest || r.Boundaries[0] != in.Request.Range.StartPTS || r.Boundaries[len(r.Boundaries)-1] != in.Request.Range.EndPTS || len(r.Boundaries)-1 > in.Request.Budget.MaxSegments {
		return review, referenceVideoError("REFERENCE_VIDEO_INVALID", "人工边界必须完整覆盖固定原范围并遵守段数预算")
	}
	if review.Revision != in.Boundary.ExpectedReviewRevision || review.Digest != in.Boundary.ExpectedReviewDigest {
		return review, referenceVideoError("REFERENCE_VIDEO_REVIEW_CHANGED", "人工分析版本已经改变，请保留草稿重新核对")
	}
	return review, nil
}
func validateReferenceBoundaryTx(ctx context.Context, tx pgx.Tx, scope Scope, in CreateReferenceVideoAnalysisV1) (domain.ReferenceVideoReviewDocumentV1, *media.ReferenceVideoAnalysisV1, error) {
	review, e := validateReferenceBoundaryVersionTx(ctx, tx, scope, in)
	if e != nil {
		return review, nil, e
	}
	b, e := readReferenceVideoBinding(ctx, tx, scope, in.Boundary.AnalysisID)
	if e != nil {
		return review, nil, e
	}
	prior, _, e := readReferenceVideoResult(ctx, tx, in.Boundary.AnalysisID, b.RunID, true)
	if e != nil {
		return review, nil, e
	}
	if prior == nil {
		return review, nil, referenceVideoError("REFERENCE_VIDEO_NOT_READY", "原分析尚未完成，不能人工重新取帧")
	}
	return review, prior, nil
}
