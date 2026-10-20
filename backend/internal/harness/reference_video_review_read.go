package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
)

type ReferenceVideoReviewViewV1 struct {
	Kind            string                                `json:"kind"`
	SchemaVersion   int                                   `json:"schemaVersion"`
	Document        domain.ReferenceVideoReviewDocumentV1 `json:"document"`
	CurrentUseState string                                `json:"currentUseState"`
}

func readReferenceVideoBoundaryResult(ctx context.Context, q branchQuery, b referenceVideoBinding, withBytes bool) (*media.ReferenceVideoSelectionV1, *domain.ReferenceVideoReviewDocumentV1, error) {
	if b.Admission.Boundary == nil {
		return nil, nil, nil
	}
	var canonical, hash, parent, run, reviewDigest string
	var total, reviewRevision int64
	e := q.QueryRow(ctx, `SELECT canonical_result,result_hash,parent_plan_id,run_id,total_bytes,review_revision,review_digest FROM reference_video_boundary_results WHERE plan_id=$1`, b.Admission.OperationID).Scan(&canonical, &hash, &parent, &run, &total, &reviewRevision, &reviewDigest)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, nil, nil
	}
	if e != nil {
		return nil, nil, e
	}
	var v media.ReferenceVideoSelectionV1
	if imageHash([]byte(canonical)) != hash || json.Unmarshal([]byte(canonical), &v) != nil || parent != b.Admission.Boundary.AnalysisID || run != b.RunID || reviewRevision != b.Admission.Boundary.ExpectedReviewRevision+1 || string(marshal(v.Request)) != string(marshal(b.Admission.Boundary.Selection)) {
		return nil, nil, referenceVideoError("REFERENCE_VIDEO_EVIDENCE_CHANGED", "原人工边界结果不可核验")
	}
	sum := int64(len(canonical))
	for i := range v.Segments {
		var raw []byte
		var sha string
		var size int64
		if e = q.QueryRow(ctx, `SELECT sha256,size,png FROM reference_video_boundary_frames WHERE plan_id=$1 AND frame_index=$2`, b.Admission.OperationID, i).Scan(&sha, &size, &raw); e != nil {
			return nil, nil, e
		}
		ev := &v.Segments[i].Evidence
		if ev.PNGBytes != size || ev.PNGSHA256 != sha || int64(len(raw)) != size || imageHash(raw) != sha {
			return nil, nil, referenceVideoError("REFERENCE_VIDEO_EVIDENCE_CHANGED", "原人工边界PNG不可核验")
		}
		ev.PNG = raw
		sum += size
	}
	if sum != total {
		return nil, nil, referenceVideoError("REFERENCE_VIDEO_EVIDENCE_CHANGED", "原人工边界总量不一致")
	}
	scope := Scope{WorkspaceID: b.Scope.WorkspaceID, ProjectID: b.Scope.ProjectID, BranchID: b.Scope.BranchID, ActorID: b.Scope.ActorID}
	original, e := readReferenceVideoBinding(ctx, q, scope, parent)
	if e != nil {
		return nil, nil, e
	}
	prior, _, e := readReferenceVideoResult(ctx, q, parent, original.RunID, true)
	if e != nil {
		return nil, nil, e
	}
	if prior == nil {
		return nil, nil, referenceVideoError("REFERENCE_VIDEO_EVIDENCE_CHANGED", "原算法记录不可核验")
	}
	if e = media.ValidateReferenceVideoSelectionEvidence(*prior, v); e != nil {
		return nil, nil, e
	}
	var document string
	if e = q.QueryRow(ctx, `SELECT canonical_document FROM reference_video_review_revisions WHERE plan_id=$1 AND revision=$2 AND operation_id=$3`, parent, reviewRevision, b.Admission.OperationID).Scan(&document); e != nil {
		return nil, nil, e
	}
	var review domain.ReferenceVideoReviewDocumentV1
	if json.Unmarshal([]byte(document), &review) != nil || review.Validate() != nil || review.Revision != reviewRevision || review.Digest != reviewDigest || review.AnalysisID != parent {
		return nil, nil, referenceVideoError("REFERENCE_VIDEO_EVIDENCE_CHANGED", "原人工边界版本不可核验")
	}
	if !withBytes {
		for i := range v.Segments {
			v.Segments[i].Evidence.PNG = nil
		}
	}
	return &v, &review, nil
}
func (s *ReferenceVideoLocal) Review(ctx context.Context, scope Scope, id string) (ReferenceVideoReviewViewV1, error) {
	var out ReferenceVideoReviewViewV1
	view, e := s.View(ctx, scope, id)
	if e != nil {
		return out, e
	}
	if view.Admission.Request.Boundary != nil {
		return out, referenceVideoError("REFERENCE_VIDEO_INVALID", "人工版本请读取原分析身份")
	}
	if view.Result == nil {
		return out, referenceVideoError("REFERENCE_VIDEO_NOT_READY", "本地分析尚未完成")
	}
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}
	doc, e := s.Store.ReferenceVideoReview(ctx, p, scope.ProjectID, scope.BranchID, id)
	if e != nil {
		return out, e
	}
	out = ReferenceVideoReviewViewV1{Kind: "reference-video-review-view", SchemaVersion: 1, Document: doc, CurrentUseState: view.CurrentUseState}
	return out, s.readAuthority(ctx, scope)
}
func (s *ReferenceVideoLocal) SaveReview(ctx context.Context, p data.Principal, scope Scope, id string, r domain.ReferenceVideoReviewWriteV1) (data.ReferenceVideoReviewReceiptV1, error) {
	var out data.ReferenceVideoReviewReceiptV1
	if _, e := s.Review(ctx, scope, id); e != nil {
		return out, e
	}
	return s.Store.SaveReferenceVideoReview(ctx, p, scope.ProjectID, id, r)
}
func (s *ReferenceVideoLocal) ReviewReceipt(ctx context.Context, p data.Principal, scope Scope, id, op string) (data.ReferenceVideoReviewReceiptV1, error) {
	var out data.ReferenceVideoReviewReceiptV1
	if _, e := s.Review(ctx, scope, id); e != nil {
		return out, e
	}
	return s.Store.ReferenceVideoReviewReceipt(ctx, p, scope.ProjectID, scope.BranchID, id, op)
}
