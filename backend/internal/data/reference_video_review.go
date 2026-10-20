package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"time"
)

type ReferenceVideoReviewScopeV1 struct {
	WorkspaceID string `json:"workspaceId"`
	ProjectID   string `json:"projectId"`
	BranchID    string `json:"branchId"`
	ActorID     string `json:"actorId"`
}
type ReferenceVideoReviewReceiptV1 struct {
	Kind             string                                 `json:"kind"`
	SchemaVersion    int                                    `json:"schemaVersion"`
	State            string                                 `json:"state"`
	Scope            ReferenceVideoReviewScopeV1            `json:"scope"`
	AnalysisID       string                                 `json:"analysisId"`
	OperationID      string                                 `json:"operationId"`
	Request          *domain.ReferenceVideoReviewWriteV1    `json:"request"`
	CanonicalRequest string                                 `json:"canonicalRequest"`
	RequestHash      string                                 `json:"requestHash"`
	Document         *domain.ReferenceVideoReviewDocumentV1 `json:"document"`
	Code             string                                 `json:"code"`
	Message          string                                 `json:"message"`
	RecordedAt       *time.Time                             `json:"recordedAt"`
}

func referenceReviewScope(p Principal, project, branch string) ReferenceVideoReviewScopeV1 {
	return ReferenceVideoReviewScopeV1{p.WorkspaceID, project, branch, p.UserID}
}
func referenceReviewCanonical(scope ReferenceVideoReviewScopeV1, id string, r domain.ReferenceVideoReviewWriteV1) string {
	return string(marshalJSON(struct {
		Scope      ReferenceVideoReviewScopeV1        `json:"scope"`
		AnalysisID string                             `json:"analysisId"`
		Request    domain.ReferenceVideoReviewWriteV1 `json:"request"`
	}{scope, id, r}))
}
func referenceReviewCorrupt() error {
	return domain.E("reference_video_evidence_changed", "原分析版本或回执不能完整核验")
}
func LockReferenceVideoReviewTx(ctx context.Context, tx pgx.Tx, id string) error {
	if !domain.ValidID(id) {
		return domain.E("invalid_argument", "分析身份无效")
	}
	_, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "production:"+id)
	return e
}
func ReferenceVideoReviewAuthorityTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, id string, write bool) error {
	// The parent always precedes current project/member/source locks.
	if e := ProductVisualMethodAuthorityTx(ctx, tx, p, project, branch, write); e != nil {
		return e
	}
	var workspace, proj, br, actor, control string
	if e := tx.QueryRow(ctx, `SELECT p.workspace_id,p.project_id,p.branch_id,p.actor_id,p.control FROM production_plans p JOIN reference_video_bindings b ON b.plan_id=p.id WHERE p.id=$1`, id).Scan(&workspace, &proj, &br, &actor, &control); e != nil {
		return e
	}
	if workspace != p.WorkspaceID || proj != project || br != branch || actor != p.UserID {
		return domain.E("not_found", "此分析不属于当前身份和分支")
	}
	if write {
		if e := ValidateReferenceVideoMethodPinTx(ctx, tx, p, project, branch, id); e != nil {
			return e
		}
	}
	if write && control != "" {
		return domain.E("reference_video_blocked", "原分析已暂停或结束，不能写入新版本")
	}
	return nil
}

// Seed reads only the typed subset needed for a deterministic review projection.
// Public result/PNG endpoints separately verify the complete media evidence.
func initialReferenceVideoReview(ctx context.Context, q querier, id string) (domain.ReferenceVideoReviewDocumentV1, error) {
	var out domain.ReferenceVideoReviewDocumentV1
	var raw, hash string
	if e := q.QueryRow(ctx, `SELECT canonical_result,result_hash FROM reference_video_results WHERE plan_id=$1`, id).Scan(&raw, &hash); e != nil {
		return out, e
	}
	var seed struct {
		SchemaVersion int                                    `json:"schemaVersion"`
		Kind          string                                 `json:"kind"`
		Request       domain.ReferenceVideoAnalysisRequestV1 `json:"request"`
		Digest        string                                 `json:"digest"`
		Segments      []struct {
			StartPTS              int64                           `json:"startPTS"`
			EndPTS                int64                           `json:"endPTS"`
			Origin                string                          `json:"origin"`
			HumanContentConfirmed bool                            `json:"humanContentConfirmed"`
			Evidence              domain.ReferenceVideoFramePinV1 `json:"evidence"`
		} `json:"segments"`
	}
	if Hash(raw) != hash || json.Unmarshal([]byte(raw), &seed) != nil || seed.SchemaVersion != 1 || seed.Kind != "reference-video-algorithm-candidates" || !domain.ValidSHA256(seed.Digest) {
		return out, referenceReviewCorrupt()
	}
	out = domain.ReferenceVideoReviewDocumentV1{SchemaVersion: 1, Kind: "reference-video-review", AnalysisID: id, AnalysisDigest: seed.Digest, ResultHash: hash, Source: seed.Request.Source, Range: seed.Request.Range, Revision: 1, Segments: []domain.ReferenceVideoReviewSegmentV1{}}
	for i, s := range seed.Segments {
		if s.HumanContentConfirmed || s.Origin != "algorithm-candidate" {
			return out, referenceReviewCorrupt()
		}
		s.Evidence.OperationID = id
		s.Evidence.SegmentIndex = i
		out.Segments = append(out.Segments, domain.ReferenceVideoReviewSegmentV1{ID: domain.ReferenceVideoReviewID(id, fmt.Sprintf("algorithm-segment:%d", i)), SourceSegmentIDs: []string{}, StartPTS: s.StartPTS, EndPTS: s.EndPTS, Origin: s.Origin, Evidence: s.Evidence})
	}
	out.Digest = domain.ReferenceVideoReviewDigest(out)
	return out, out.Validate()
}
func ReferenceVideoReviewTx(ctx context.Context, q querier, id string) (domain.ReferenceVideoReviewDocumentV1, error) {
	var out domain.ReferenceVideoReviewDocumentV1
	var raw, hash string
	var revision int64
	e := q.QueryRow(ctx, `SELECT revision,document_hash,canonical_document FROM reference_video_reviews WHERE plan_id=$1`, id).Scan(&revision, &hash, &raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return initialReferenceVideoReview(ctx, q, id)
	}
	if e != nil {
		return out, e
	}
	if json.Unmarshal([]byte(raw), &out) != nil || out.AnalysisID != id || out.Revision != revision || out.Digest != hash || string(marshalJSON(out)) != raw {
		return out, referenceReviewCorrupt()
	}
	return out, out.Validate()
}
func CommitReferenceVideoReviewTx(ctx context.Context, tx pgx.Tx, id, operation string, prior, next domain.ReferenceVideoReviewDocumentV1) error {
	if e := prior.Validate(); e != nil {
		return e
	}
	if e := next.Validate(); e != nil {
		return e
	}
	if prior.AnalysisID != id || next.AnalysisID != id || next.Revision != prior.Revision+1 || next.AnalysisDigest != prior.AnalysisDigest || next.ResultHash != prior.ResultHash || next.Source != prior.Source || next.Range != prior.Range {
		return referenceReviewCorrupt()
	}
	current, e := ReferenceVideoReviewTx(ctx, tx, id)
	if e != nil {
		return e
	}
	if current.Revision != prior.Revision || current.Digest != prior.Digest {
		return domain.ReferenceVideoConflict("分析版本已改变，未覆盖原稿")
	}
	if _, e = tx.Exec(ctx, `INSERT INTO reference_video_review_revisions(plan_id,revision,document_hash,canonical_document) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`, id, prior.Revision, prior.Digest, string(marshalJSON(prior))); e != nil {
		return e
	}
	var before string
	if e = tx.QueryRow(ctx, `SELECT canonical_document FROM reference_video_review_revisions WHERE plan_id=$1 AND revision=$2`, id, prior.Revision).Scan(&before); e != nil {
		return e
	}
	if before != string(marshalJSON(prior)) {
		return referenceReviewCorrupt()
	}
	if _, e = tx.Exec(ctx, `INSERT INTO reference_video_review_revisions(plan_id,revision,document_hash,canonical_document,operation_id) VALUES($1,$2,$3,$4,$5)`, id, next.Revision, next.Digest, string(marshalJSON(next)), operation); e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO reference_video_reviews(plan_id,revision,document_hash,canonical_document) VALUES($1,$2,$3,$4) ON CONFLICT(plan_id) DO UPDATE SET revision=EXCLUDED.revision,document_hash=EXCLUDED.document_hash,canonical_document=EXCLUDED.canonical_document,updated_at=now()`, id, next.Revision, next.Digest, string(marshalJSON(next)))
	return e
}
func ReadReferenceVideoReviewReceiptTx(ctx context.Context, q querier, scope ReferenceVideoReviewScopeV1, id, op string) (ReferenceVideoReviewReceiptV1, error) {
	out := ReferenceVideoReviewReceiptV1{Kind: "reference-video-review-receipt", SchemaVersion: 1, State: "not_found", Scope: scope, AnalysisID: id, OperationID: op}
	var plan, w, p, b, a, state, canonical, hash string
	var raw []byte
	e := q.QueryRow(ctx, `SELECT plan_id,workspace_id::text,project_id::text,branch_id::text,actor_id::text,state,canonical_request,request_hash,receipt FROM reference_video_review_operations WHERE operation_id=$1`, op).Scan(&plan, &w, &p, &b, &a, &state, &canonical, &hash, &raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if plan != id || (ReferenceVideoReviewScopeV1{w, p, b, a}) != scope {
		return out, domain.E("reference_video_id_occupied", "原操作身份属于其他请求范围")
	}
	if json.Unmarshal(raw, &out) != nil || out.Kind != "reference-video-review-receipt" || out.SchemaVersion != 1 || out.Scope != scope || out.AnalysisID != id || out.OperationID != op || out.Request == nil || out.Request.OperationID != op || out.Request.BranchID != scope.BranchID || out.State != state || out.CanonicalRequest != canonical || out.RequestHash != hash || Hash(canonical) != hash || canonical != referenceReviewCanonical(scope, id, *out.Request) || out.RecordedAt == nil {
		return out, referenceReviewCorrupt()
	}
	switch state {
	case "accepted":
		if out.Document == nil || out.Document.AnalysisID != id || out.Document.Revision != out.Request.ExpectedRevision+1 || out.Document.Validate() != nil || out.Code != "" || out.Message != "" {
			return out, referenceReviewCorrupt()
		}
		var document string
		if e = q.QueryRow(ctx, `SELECT canonical_document FROM reference_video_review_revisions WHERE plan_id=$1 AND revision=$2 AND operation_id=$3`, id, out.Document.Revision, op).Scan(&document); e != nil {
			return out, e
		}
		if document != string(marshalJSON(out.Document)) {
			return out, referenceReviewCorrupt()
		}
	case "rejected":
		if out.Document != nil || (out.Code != "reference_video_conflict" && out.Code != "reference_video_source_changed") {
			return out, referenceReviewCorrupt()
		}
	default:
		return out, referenceReviewCorrupt()
	}
	return out, nil
}
func (s *Store) ReferenceVideoReview(ctx context.Context, p Principal, project, branch, id string) (domain.ReferenceVideoReviewDocumentV1, error) {
	var out domain.ReferenceVideoReviewDocumentV1
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = ReferenceVideoReviewAuthorityTx(ctx, tx, p, project, branch, id, false); e != nil {
		return out, e
	}
	out, e = ReferenceVideoReviewTx(ctx, tx, id)
	if e != nil {
		return out, e
	}
	if out.Source.WorkspaceID != p.WorkspaceID || out.Source.ProjectID != project || out.Source.BranchID != branch || out.Source.ActorID != p.UserID {
		return out, referenceReviewCorrupt()
	}
	return out, s.CheckProject(ctx, p, project)
}
func (s *Store) ReferenceVideoReviewReceipt(ctx context.Context, p Principal, project, branch, id, op string) (ReferenceVideoReviewReceiptV1, error) {
	var out ReferenceVideoReviewReceiptV1
	if !domain.ValidID(op) || !domain.ValidID(id) {
		return out, domain.E("invalid_argument", "原分析或操作身份无效")
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = ReferenceVideoReviewAuthorityTx(ctx, tx, p, project, branch, id, false); e != nil {
		return out, e
	}
	out, e = ReadReferenceVideoReviewReceiptTx(ctx, tx, referenceReviewScope(p, project, branch), id, op)
	if e != nil {
		return out, e
	}
	return out, s.CheckProject(ctx, p, project)
}
func (s *Store) SaveReferenceVideoReview(ctx context.Context, p Principal, project, id string, r domain.ReferenceVideoReviewWriteV1) (ReferenceVideoReviewReceiptV1, error) {
	var out ReferenceVideoReviewReceiptV1
	if e := r.Validate(); e != nil {
		return out, e
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = LockReferenceVideoReviewTx(ctx, tx, id); e != nil {
		return out, e
	}
	if e = ReferenceVideoReviewAuthorityTx(ctx, tx, p, project, r.BranchID, id, true); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "reference-video-review:"+r.OperationID); e != nil {
		return out, e
	}
	scope := referenceReviewScope(p, project, r.BranchID)
	canonical := referenceReviewCanonical(scope, id, r)
	out, e = ReadReferenceVideoReviewReceiptTx(ctx, tx, scope, id, r.OperationID)
	if e != nil {
		return out, e
	}
	if out.State != "not_found" {
		if out.CanonicalRequest != canonical {
			return out, domain.E("idempotency_conflict", "同一操作不能更换原保存请求")
		}
		return out, nil
	}
	current, e := ReferenceVideoReviewTx(ctx, tx, id)
	if e != nil {
		return out, e
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return out, e
	}
	at = at.UTC()
	out = ReferenceVideoReviewReceiptV1{Kind: "reference-video-review-receipt", SchemaVersion: 1, State: "accepted", Scope: scope, AnalysisID: id, OperationID: r.OperationID, Request: &r, CanonicalRequest: canonical, RequestHash: Hash(canonical), RecordedAt: &at}
	changed, e := domain.ApplyReferenceVideoReviewWrite(current, r)
	if e == nil {
		e = ValidateReferenceVideoSourceTx(ctx, tx, p, current.Source, true)
	}
	if e != nil {
		var de *domain.Error
		if !errors.As(e, &de) || (de.Code != "reference_video_conflict" && de.Code != "reference_video_source_changed") {
			return out, e
		}
		out.State = "rejected"
		out.Code = de.Code
		out.Message = de.Message
	} else {
		if e = CommitReferenceVideoReviewTx(ctx, tx, id, r.OperationID, current, changed); e != nil {
			return out, e
		}
		out.Document = &changed
	}
	if _, e = tx.Exec(ctx, `INSERT INTO reference_video_review_operations(operation_id,plan_id,workspace_id,project_id,branch_id,actor_id,state,canonical_request,request_hash,receipt) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, r.OperationID, id, p.WorkspaceID, project, r.BranchID, p.UserID, out.State, canonical, out.RequestHash, marshalJSON(out)); e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	return s.ReferenceVideoReviewReceipt(ctx, p, project, r.BranchID, id, r.OperationID)
}
