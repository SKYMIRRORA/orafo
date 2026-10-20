package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"reflect"
	"time"
)

type LongVideoCoverReviewPreviewRequestV1 struct {
	SchemaVersion    int    `json:"schemaVersion"`
	InvocationID     string `json:"invocationId"`
	BranchID         string `json:"branchId"`
	CoverOperationID string `json:"coverOperationId"`
	OperationID      string `json:"operationId"`
}

func (v *LongVideoCoverReviewPreviewRequestV1) UnmarshalJSON(raw []byte) error {
	type p LongVideoCoverReviewPreviewRequestV1
	return domain.StrictFilmJSON(raw, (*p)(v), []string{"schemaVersion", "invocationId", "branchId", "coverOperationId", "operationId"})
}
func (v LongVideoCoverReviewPreviewRequestV1) Validate() error {
	if v.SchemaVersion != 1 {
		return domain.E("long_video_cover_invalid", "封面核对需要完整版本")
	}
	for _, id := range []string{v.InvocationID, v.BranchID, v.CoverOperationID, v.OperationID} {
		if !domain.ValidID(id) {
			return domain.E("long_video_cover_invalid", "封面核对需要完整原操作身份")
		}
	}
	return nil
}

type LongVideoCoverReviewPlanV1 struct {
	SchemaVersion   int                                  `json:"schemaVersion"`
	Kind            string                               `json:"kind"`
	Request         LongVideoCoverReviewPreviewRequestV1 `json:"request"`
	Scope           data.LongVideoMethodScopeV1          `json:"scope"`
	MethodRevision  int64                                `json:"methodRevision"`
	CoverPlanDigest string                               `json:"coverPlanDigest"`
	Candidate       LongVideoCoverCandidateV1            `json:"candidate"`
	DesignID        string                               `json:"designId"`
	DesignRevision  int64                                `json:"designRevision"`
	VariantBranchID string                               `json:"variantBranchId"`
	CheckIDs        []string                             `json:"checkIds"`
	Digest          string                               `json:"digest"`
}

func (v *LongVideoCoverReviewPlanV1) UnmarshalJSON(raw []byte) error {
	type p LongVideoCoverReviewPlanV1
	return domain.StrictFilmJSON(raw, (*p)(v), []string{"schemaVersion", "kind", "request", "scope", "methodRevision", "coverPlanDigest", "candidate", "designId", "designRevision", "variantBranchId", "checkIds", "digest"})
}
func longVideoCoverReviewDigest(v LongVideoCoverReviewPlanV1) string {
	v.Digest = ""
	return domain.LongVideoMethodHash(v)
}

var longVideoCoverCheckIDs = []string{"actual-source-frame", "current-crop", "complete-readable-title"}

func (v LongVideoCoverReviewPlanV1) Validate() error {
	if v.SchemaVersion != 1 || v.Kind != "long-video-cover-review-preview" || v.Request.Validate() != nil || v.Scope.BranchID != v.Request.BranchID || v.MethodRevision < 1 || v.DesignRevision < 1 || !domain.ValidID(v.DesignID) || !domain.ValidID(v.VariantBranchID) || !domain.ValidSHA256(v.CoverPlanDigest) || v.Candidate.PlanDigest != v.CoverPlanDigest || !reflect.DeepEqual(v.CheckIDs, longVideoCoverCheckIDs) || v.Digest != longVideoCoverReviewDigest(v) {
		return domain.E("long_video_cover_invalid", "封面独立核对预览不完整")
	}
	return nil
}

type LongVideoCoverReviewRequestV1 struct {
	Plan                 LongVideoCoverReviewPlanV1 `json:"plan"`
	ViewedActualImage    bool                       `json:"viewedActualImage"`
	AcknowledgedCheckIDs []string                   `json:"acknowledgedCheckIds"`
}

func (v *LongVideoCoverReviewRequestV1) UnmarshalJSON(raw []byte) error {
	type p LongVideoCoverReviewRequestV1
	return domain.StrictFilmJSON(raw, (*p)(v), []string{"plan", "viewedActualImage", "acknowledgedCheckIds"})
}
func (v LongVideoCoverReviewRequestV1) Validate() error {
	if v.Plan.Validate() != nil || !v.ViewedActualImage || !reflect.DeepEqual(v.AcknowledgedCheckIDs, longVideoCoverCheckIDs) {
		return domain.E("long_video_cover_review_required", "请实际查看原片帧、当前构图和完整标题后逐项核对")
	}
	return nil
}

type LongVideoCoverReviewReceiptV1 struct {
	SchemaVersion    int                           `json:"schemaVersion"`
	Kind             string                        `json:"kind"`
	State            string                        `json:"state"`
	Request          LongVideoCoverReviewRequestV1 `json:"request"`
	Scope            data.LongVideoMethodScopeV1   `json:"scope"`
	CanonicalRequest string                        `json:"canonicalRequest"`
	RequestHash      string                        `json:"requestHash"`
	Revision         int64                         `json:"revision"`
	RecordedAt       time.Time                     `json:"recordedAt"`
	Code             string                        `json:"code,omitempty"`
	Message          string                        `json:"message,omitempty"`
}

const longVideoCoverReviewColumns = `operation_id::text,invocation_id,cover_operation_id::text,receipt,recorded_at`

func scanLongVideoCoverReview(row pgx.Row) (out LongVideoCoverReviewReceiptV1, e error) {
	var op, inv, cover string
	var raw []byte
	var at time.Time
	if e = row.Scan(&op, &inv, &cover, &raw, &at); e != nil {
		return
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "long-video-cover-review" || out.State != "applied" || out.Code != "" || out.Message != "" || out.Request.Validate() != nil || out.Request.Plan.Request.OperationID != op || out.Request.Plan.Request.CoverOperationID != cover || out.Request.Plan.Request.InvocationID != inv || out.Scope != out.Request.Plan.Scope || out.Revision != out.Request.Plan.MethodRevision+1 || !out.RecordedAt.Equal(at) || out.CanonicalRequest != string(marshal(out.Request)) || out.RequestHash != imageHash([]byte(out.CanonicalRequest)) {
		return out, invocationError("LONG_VIDEO_RECORD_UNVERIFIABLE", "原封面核对回执无法核验")
	}
	return
}
func (s *LongVideoLocal) previewCoverReviewTx(ctx context.Context, tx pgx.Tx, scope Scope, in LongVideoCoverReviewPreviewRequestV1) (out LongVideoCoverReviewPlanV1, e error) {
	if e = in.Validate(); e != nil {
		return
	}
	if in.BranchID != scope.BranchID {
		return out, pgx.ErrNoRows
	}
	if e = longVideoCoverReadAuthority(ctx, tx, scope, in.InvocationID); e != nil {
		return
	}
	cover, e := scanLongVideoCover(tx.QueryRow(ctx, `SELECT `+longVideoCoverColumns+` FROM long_video_method_cover_jobs j WHERE j.operation_id=$1 AND j.invocation_id=$2`, in.CoverOperationID, in.InvocationID))
	if e != nil {
		return out, e
	}
	if cover.Plan == nil || cover.Candidate == nil || cover.JobState != "delivered" {
		return out, invocationError("LONG_VIDEO_COVER_PENDING", "真实封面原件尚未完成")
	}
	plan, c := *cover.Plan, *cover.Candidate
	actual, e := PreviewLongVideoCoverTx(s.sourceContext(ctx), tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID, Role: "editor"}, scope.ProjectID, plan.Request, plan.Profile, true)
	if e != nil {
		return out, e
	}
	if !SameLongVideoCoverIntent(actual, plan) {
		return out, invocationError("LONG_VIDEO_COVER_CHANGED", "原片切口或横竖版构图已变化，请制作新的封面")
	}
	var raw []byte
	var revision int64
	if e = tx.QueryRow(ctx, `SELECT revision,properties FROM creative_entities WHERE id=$1 AND project_id=$2 AND branch_id=$3 AND type='design' FOR SHARE`, plan.DesignID, scope.ProjectID, plan.Request.VariantBranchID).Scan(&revision, &raw); e != nil {
		return
	}
	var props domain.Row
	if json.Unmarshal(raw, &props) != nil || domain.LongVideoMethodHash(props) != c.DesignDigest {
		return out, invocationError("LONG_VIDEO_COVER_CHANGED", "可编辑封面标题或图层已变化，旧PNG不能通过当前核对")
	}
	for _, item := range []struct {
		asset, take, sha, op string
		size                 int64
	}{{c.AssetID, c.TakeID, c.SHA256, "cover-publication", c.Bytes}, {c.FrameAssetID, c.FrameTakeID, c.Frame.SHA256, "cover-frame", int64(c.Frame.Size)}, {c.CropAssetID, c.CropTakeID, c.Crop.SHA256, "cover-crop", int64(c.Crop.Size)}} {
		var sha, mime string
		var size int64
		var provenance []byte
		if e = tx.QueryRow(ctx, `SELECT a.sha256,a.size,a.mime_type,t.provenance FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id=$1 AND t.asset_id=$2 AND t.workspace_id=$3 AND t.project_id=$4 AND t.branch_id=$5 FOR SHARE OF t,a`, item.take, item.asset, scope.WorkspaceID, scope.ProjectID, plan.Request.VariantBranchID).Scan(&sha, &size, &mime, &provenance); e != nil {
			return
		}
		var p domain.Row
		if json.Unmarshal(provenance, &p) != nil || domain.String(p, "operationId") != domain.LongVideoMethodID(in.CoverOperationID, item.op) || domain.String(p, "planDigest") != plan.Digest || domain.String(p, "inputDigest") != c.InputDigest || sha != item.sha || size != item.size || mime != "image/png" {
			return out, invocationError("LONG_VIDEO_RECORD_UNVERIFIABLE", "封面、原帧或构图原件登记内容不同")
		}
		file, err := s.Assets.Resolve(ctx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID, Role: "editor"}, item.asset)
		if err != nil {
			return out, err
		}
		sum, n, err := objectstore.HashFileContext(ctx, file)
		if err != nil {
			return out, err
		}
		if sum != sha || n != size {
			return out, invocationError("LONG_VIDEO_RECORD_UNVERIFIABLE", "封面完整物理原件不同")
		}
	}
	out = LongVideoCoverReviewPlanV1{SchemaVersion: 1, Kind: "long-video-cover-review-preview", Request: in, Scope: plan.Scope, MethodRevision: actual.MethodRevision, CoverPlanDigest: plan.Digest, Candidate: c, DesignID: plan.DesignID, DesignRevision: revision, VariantBranchID: plan.Request.VariantBranchID, CheckIDs: append([]string(nil), longVideoCoverCheckIDs...)}
	out.Digest = longVideoCoverReviewDigest(out)
	return out, out.Validate()
}
func (s *LongVideoLocal) PreviewCoverReview(ctx context.Context, scope Scope, in LongVideoCoverReviewPreviewRequestV1) (out LongVideoCoverReviewPlanV1, e error) {
	if s == nil || s.Repo == nil || s.Assets == nil {
		return out, invocationError("LONG_VIDEO_COVER_UNAVAILABLE", "原封面核对服务不可用")
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return
	}
	defer tx.Rollback(ctx)
	return s.previewCoverReviewTx(ctx, tx, scope, in)
}
func (s *LongVideoLocal) reviewCover(ctx context.Context, scope Scope, in LongVideoCoverReviewRequestV1) (out LongVideoCoverReviewReceiptV1, e error) {
	if e = in.Validate(); e != nil {
		return
	}
	if in.Plan.Scope != longVideoCoverScope(scope) {
		return out, pgx.ErrNoRows
	}
	if s == nil || s.Repo == nil {
		return out, invocationError("LONG_VIDEO_COVER_UNAVAILABLE", "原封面核对服务不可用")
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return
	}
	defer tx.Rollback(ctx)
	for _, key := range []string{"production:" + in.Plan.Request.InvocationID, "long-video-cover-review:" + in.Plan.Request.OperationID} {
		if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, key); e != nil {
			return
		}
	}
	if e = longVideoCoverReadAuthority(ctx, tx, scope, in.Plan.Request.InvocationID); e != nil {
		return
	}
	if e = lockTextRevisionAuthority(ctx, tx, scope); e != nil {
		return
	}
	canonical := string(marshal(in))
	hash := imageHash([]byte(canonical))
	old, e := lookupLongVideoCoverReviewTx(ctx, tx, in.Plan.Request.OperationID)
	if e == nil {
		if old.Scope != in.Plan.Scope || old.CanonicalRequest != canonical || old.RequestHash != hash {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原封面核对不能替换完整声明")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	actual, e := s.previewCoverReviewTx(ctx, tx, scope, in.Plan.Request)
	if e != nil {
		return out, e
	}
	if !reflect.DeepEqual(actual, in.Plan) {
		return out, invocationError("LONG_VIDEO_COVER_CHANGED", "封面原件、当前版本或核对预览已变化")
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return
	}
	at = at.UTC()
	out = LongVideoCoverReviewReceiptV1{SchemaVersion: 1, Kind: "long-video-cover-review", State: "applied", Request: in, Scope: in.Plan.Scope, CanonicalRequest: canonical, RequestHash: hash, Revision: in.Plan.MethodRevision + 1, RecordedAt: at}
	if _, e = tx.Exec(ctx, `INSERT INTO long_video_method_cover_reviews(operation_id,invocation_id,cover_operation_id,receipt,recorded_at)VALUES($1,$2,$3,$4,$5)`, in.Plan.Request.OperationID, in.Plan.Request.InvocationID, in.Plan.Request.CoverOperationID, marshal(out), at); e != nil {
		return
	}
	if _, e = tx.Exec(ctx, `UPDATE long_video_method_invocations SET revision=revision+1 WHERE invocation_id=$1`, in.Plan.Request.InvocationID); e != nil {
		return
	}
	return out, tx.Commit(ctx)
}
func (s *LongVideoLocal) CoverReview(ctx context.Context, scope Scope, inv, op string) (out LongVideoCoverReviewReceiptV1, e error) {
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
	out, e = lookupLongVideoCoverReviewTx(ctx, tx, op)
	if e != nil {
		return
	}
	if out.Scope != longVideoCoverScope(scope) || out.Request.Plan.Request.InvocationID != inv {
		return out, pgx.ErrNoRows
	}
	return out, tx.Commit(ctx)
}
