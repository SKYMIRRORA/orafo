package harness

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

type InterviewCoverReviewPreviewRequestV1 struct {
	SchemaVersion    int    `json:"schemaVersion"`
	InvocationID     string `json:"invocationId"`
	BranchID         string `json:"branchId"`
	OperationID      string `json:"operationId"`
	CoverOperationID string `json:"coverOperationId"`
}

func (v *InterviewCoverReviewPreviewRequestV1) UnmarshalJSON(raw []byte) error {
	type p InterviewCoverReviewPreviewRequestV1
	return domain.StrictFilmJSON(raw, (*p)(v), []string{"schemaVersion", "invocationId", "branchId", "operationId", "coverOperationId"})
}
func (v InterviewCoverReviewPreviewRequestV1) validate() error {
	if v.SchemaVersion != 1 {
		return invocationError("INTERVIEW_COVER_INVALID", "封面核对版本无效")
	}
	for _, id := range []string{v.InvocationID, v.BranchID, v.OperationID, v.CoverOperationID} {
		if !domain.ValidProjectRecipeID(id) {
			return invocationError("INTERVIEW_COVER_INVALID", "封面核对需要完整原身份")
		}
	}
	return nil
}

type InterviewCoverReviewPlanV1 struct {
	SchemaVersion  int                                  `json:"schemaVersion"`
	Kind           string                               `json:"kind"`
	Request        InterviewCoverReviewPreviewRequestV1 `json:"request"`
	Scope          data.InterviewMethodScopeV1          `json:"scope"`
	MethodRevision int64                                `json:"methodRevision"`
	DesignRevision int64                                `json:"designRevision"`
	DesignDigest   string                               `json:"designDigest"`
	Candidate      InterviewCoverCandidateV1            `json:"candidate"`
	Checks         []string                             `json:"checks"`
	Digest         string                               `json:"digest"`
}

func (v *InterviewCoverReviewPlanV1) UnmarshalJSON(raw []byte) error {
	type p InterviewCoverReviewPlanV1
	return domain.StrictFilmJSON(raw, (*p)(v), []string{"schemaVersion", "kind", "request", "scope", "methodRevision", "designRevision", "designDigest", "candidate", "checks", "digest"})
}
func interviewCoverReviewDigest(v InterviewCoverReviewPlanV1) string {
	v.Digest = ""
	return imageHash(marshal(v))
}

type InterviewCoverReviewRequestV1 struct {
	Plan                 InterviewCoverReviewPlanV1 `json:"plan"`
	ViewedActualImage    bool                       `json:"viewedActualImage"`
	AcknowledgedCheckIDs []string                   `json:"acknowledgedCheckIds"`
}

func (v *InterviewCoverReviewRequestV1) UnmarshalJSON(raw []byte) error {
	type p InterviewCoverReviewRequestV1
	return domain.StrictFilmJSON(raw, (*p)(v), []string{"plan", "viewedActualImage", "acknowledgedCheckIds"})
}
func (v InterviewCoverReviewRequestV1) validate() error {
	if v.Plan.Request.validate() != nil || v.Plan.SchemaVersion != 1 || v.Plan.Kind != "interview-cover-review-preview" || v.Plan.Digest != interviewCoverReviewDigest(v.Plan) || v.Plan.MethodRevision < 1 || v.Plan.DesignRevision < 1 || !domain.ValidSHA256(v.Plan.DesignDigest) || !v.ViewedActualImage || !reflect.DeepEqual(v.Plan.Checks, []string{"copy-complete", "legibility", "appearance"}) || len(v.AcknowledgedCheckIDs) != 3 {
		return invocationError("INTERVIEW_COVER_REVIEW_REQUIRED", "请查看实际完整封面，独立核对完整文案、可读性和图面")
	}
	seen := map[string]bool{}
	for _, id := range v.AcknowledgedCheckIDs {
		if seen[id] {
			return invocationError("INTERVIEW_COVER_REVIEW_REQUIRED", "封面核对项目不能重复")
		}
		seen[id] = true
	}
	for _, id := range v.Plan.Checks {
		if !seen[id] {
			return invocationError("INTERVIEW_COVER_REVIEW_REQUIRED", "封面仍有未核对项目")
		}
	}
	return nil
}

type InterviewCoverReviewReceiptV1 struct {
	SchemaVersion    int                            `json:"schemaVersion"`
	Kind             string                         `json:"kind"`
	State            string                         `json:"state"`
	Scope            data.InterviewMethodScopeV1    `json:"scope"`
	InvocationID     string                         `json:"invocationId"`
	OperationID      string                         `json:"operationId"`
	Request          *InterviewCoverReviewRequestV1 `json:"request,omitempty"`
	CanonicalRequest string                         `json:"canonicalRequest"`
	RequestHash      string                         `json:"requestHash"`
	Revision         int64                          `json:"revision"`
	Code             string                         `json:"code,omitempty"`
	Message          string                         `json:"message,omitempty"`
	RecordedAt       *time.Time                     `json:"recordedAt,omitempty"`
}

const interviewCoverReviewColumns = `operation_id::text,invocation_id,canonical_request,request_hash,receipt,recorded_at`

func scanInterviewCoverReview(row pgx.Row) (out InterviewCoverReviewReceiptV1, e error) {
	var op, inv, c, h string
	var raw []byte
	var at time.Time
	if e = row.Scan(&op, &inv, &c, &h, &raw, &at); e != nil {
		return
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "interview-cover-review-receipt" || out.State != "applied" || out.Request == nil || out.Request.validate() != nil || out.OperationID != op || out.InvocationID != inv || out.Scope != out.Request.Plan.Scope || out.Request.Plan.Request.OperationID != op || out.Request.Plan.Request.InvocationID != inv || out.CanonicalRequest != c || out.RequestHash != h || imageHash([]byte(c)) != h || c != string(marshal(*out.Request)) || out.RecordedAt == nil || !out.RecordedAt.Equal(at) || out.Revision != out.Request.Plan.MethodRevision+1 {
		return out, invocationError("INTERVIEW_RECORD_UNVERIFIABLE", "原封面核对完整回执不同")
	}
	return
}
func (s *InterviewLocal) CoverReview(ctx context.Context, scope Scope, inv, op string) (out InterviewCoverReviewReceiptV1, e error) {
	out = InterviewCoverReviewReceiptV1{SchemaVersion: 1, Kind: "interview-cover-review-receipt", State: "not_found", Scope: interviewCoverScope(scope), InvocationID: inv, OperationID: op}
	if s == nil || s.Repo == nil || !domain.ValidProjectRecipeID(op) {
		return out, invocationError("INTERVIEW_COVER_INVALID", "原封面核对身份无效")
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = interviewCoverReadAuthority(ctx, tx, scope, inv); e != nil {
		return out, e
	}
	prior, e := scanInterviewCoverReview(tx.QueryRow(ctx, `SELECT `+interviewCoverReviewColumns+` FROM interview_method_cover_reviews WHERE operation_id=$1`, op))
	if errors.Is(e, pgx.ErrNoRows) {
		prior, e = scanInterviewCoverReviewRejection(tx.QueryRow(ctx, `SELECT `+interviewCoverReviewColumns+` FROM interview_method_cover_review_rejections WHERE operation_id=$1`, op))
	}
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if prior.Scope != out.Scope || prior.InvocationID != inv {
		return out, pgx.ErrNoRows
	}
	return prior, tx.Commit(ctx)
}
func (s *InterviewLocal) verifyCoverFile(ctx context.Context, scope Scope, admitted InterviewCoverReceiptV1) error {
	c := admitted.Candidate
	if c == nil || admitted.Plan == nil || s.Assets == nil {
		return invocationError("INTERVIEW_COVER_REVIEW_REQUIRED", "实际封面文件还未完成")
	}
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}
	a, e := s.Store.Asset(ctx, p, c.AssetID)
	if e != nil {
		return e
	}
	if domain.String(a, "workspace_id") != scope.WorkspaceID || domain.String(a, "project_id") != scope.ProjectID || domain.String(a, "mime_type") != "image/png" || domain.String(a, "sha256") != c.SHA256 || int64(domain.Number(a, "size")) != c.Bytes || int(domain.Number(a, "width")) != c.Width || int(domain.Number(a, "height")) != c.Height {
		return invocationError("INTERVIEW_RECORD_UNVERIFIABLE", "实际封面元数据与原任务不同")
	}
	path, e := s.Assets.Resolve(ctx, p, c.AssetID)
	if e != nil {
		return e
	}
	hash, size, e := objectstore.HashFileContext(ctx, path)
	if e != nil {
		return e
	}
	if hash != c.SHA256 || size != c.Bytes {
		return invocationError("INTERVIEW_RECORD_UNVERIFIABLE", "完整封面字节已变化")
	}
	return nil
}
func (s *InterviewLocal) PreviewCoverReview(ctx context.Context, scope Scope, in InterviewCoverReviewPreviewRequestV1) (out InterviewCoverReviewPlanV1, e error) {
	if e = in.validate(); e != nil {
		return
	}
	if in.BranchID != scope.BranchID {
		return out, pgx.ErrNoRows
	}
	cover, e := s.Cover(ctx, scope, in.InvocationID, in.CoverOperationID)
	if e != nil {
		return out, e
	}
	if cover.JobState != "delivered" || cover.Plan == nil || cover.Candidate == nil {
		return out, invocationError("INTERVIEW_COVER_REVIEW_REQUIRED", "需要实际完成并保存的封面图片")
	}
	current, e := s.PreviewCover(ctx, scope, cover.Plan.Request)
	if e != nil {
		return out, e
	}
	if !SameInterviewCoverIntent(current, *cover.Plan) {
		return out, invocationError("INTERVIEW_COVER_CHANGED", "设计或字体环境已经变化，请制作当前封面再核对")
	}
	if e = s.verifyCoverFile(ctx, scope, cover); e != nil {
		return out, e
	}
	out = InterviewCoverReviewPlanV1{SchemaVersion: 1, Kind: "interview-cover-review-preview", Request: in, Scope: interviewCoverScope(scope), MethodRevision: current.MethodRevision, DesignRevision: current.DesignRevision, DesignDigest: current.DesignDigest, Candidate: *cover.Candidate, Checks: []string{"copy-complete", "legibility", "appearance"}}
	out.Digest = interviewCoverReviewDigest(out)
	return out, nil
}
func (s *InterviewLocal) reviewCover(ctx context.Context, scope Scope, in InterviewCoverReviewRequestV1) (out InterviewCoverReviewReceiptV1, e error) {
	if e = in.validate(); e != nil {
		return
	}
	if in.Plan.Scope != interviewCoverScope(scope) {
		return out, pgx.ErrNoRows
	}
	q := in.Plan.Request
	c := string(marshal(in))
	h := imageHash([]byte(c))
	old, e := s.CoverReview(ctx, scope, q.InvocationID, q.OperationID)
	if e != nil {
		return out, e
	}
	if old.State != "not_found" {
		if old.CanonicalRequest != c || old.RequestHash != h {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "同一封面核对身份不能替换图片或声明")
		}
		return old, nil
	}
	fresh, e := s.PreviewCoverReview(ctx, scope, q)
	if e != nil || !reflect.DeepEqual(fresh, in.Plan) {
		// A concurrent identical declaration may already have advanced the
		// method revision. Recover its original receipt before reporting stale.
		prior, readErr := s.CoverReview(ctx, scope, q.InvocationID, q.OperationID)
		if readErr != nil {
			return out, readErr
		}
		if prior.State != "not_found" {
			if prior.CanonicalRequest != c || prior.RequestHash != h {
				return out, invocationError("IDEMPOTENCY_CONFLICT", "原封面核对内容不同")
			}
			return prior, nil
		}
		if e != nil {
			return out, e
		}
		return out, invocationError("INTERVIEW_COVER_CHANGED", "实际封面或当前核对预览已经变化")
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
	if e = interviewCoverReadAuthority(ctx, tx, scope, q.InvocationID); e != nil {
		return
	}
	old, e = scanInterviewCoverReview(tx.QueryRow(ctx, `SELECT `+interviewCoverReviewColumns+` FROM interview_method_cover_reviews WHERE operation_id=$1`, q.OperationID))
	if errors.Is(e, pgx.ErrNoRows) {
		old, e = scanInterviewCoverReviewRejection(tx.QueryRow(ctx, `SELECT `+interviewCoverReviewColumns+` FROM interview_method_cover_review_rejections WHERE operation_id=$1`, q.OperationID))
	}
	if e == nil {
		if old.CanonicalRequest != c || old.RequestHash != h {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原封面核对内容不同")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	cover, e := scanInterviewCover(tx.QueryRow(ctx, `SELECT `+interviewCoverColumns+` FROM interview_method_cover_jobs j WHERE j.operation_id=$1 AND j.invocation_id=$2`, q.CoverOperationID, q.InvocationID))
	if e != nil {
		return out, e
	}
	if cover.Candidate == nil || cover.Plan == nil || !reflect.DeepEqual(*cover.Candidate, in.Plan.Candidate) {
		return out, invocationError("INTERVIEW_COVER_CHANGED", "实际封面候选不同")
	}
	actual, e := PreviewInterviewCoverTx(s.Repo.interviewSourceContext(ctx), tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID, Role: "editor"}, scope.ProjectID, cover.Plan.Request, cover.Plan.Profile, true)
	if e != nil {
		return out, e
	}
	if actual.MethodRevision != in.Plan.MethodRevision || actual.DesignRevision != in.Plan.DesignRevision || actual.DesignDigest != in.Plan.DesignDigest || !SameInterviewCoverIntent(actual, *cover.Plan) {
		return out, invocationError("INTERVIEW_COVER_CHANGED", "当前设计或制作修订已变化")
	}
	if e = s.verifyCoverFile(ctx, scope, cover); e != nil {
		return out, e
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return
	}
	at = at.UTC()
	out = InterviewCoverReviewReceiptV1{SchemaVersion: 1, Kind: "interview-cover-review-receipt", State: "applied", Scope: in.Plan.Scope, InvocationID: q.InvocationID, OperationID: q.OperationID, Request: &in, CanonicalRequest: c, RequestHash: h, Revision: in.Plan.MethodRevision + 1, RecordedAt: &at}
	if _, e = tx.Exec(ctx, `INSERT INTO interview_method_cover_reviews(operation_id,invocation_id,cover_operation_id,canonical_request,request_hash,receipt,recorded_at)VALUES($1,$2,$3,$4,$5,$6,$7)`, q.OperationID, q.InvocationID, q.CoverOperationID, c, h, marshal(out), at); e != nil {
		return
	}
	if _, e = tx.Exec(ctx, `UPDATE interview_method_invocations SET revision=revision+1 WHERE invocation_id=$1`, q.InvocationID); e != nil {
		return
	}
	return out, tx.Commit(ctx)
}
