package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/artboard"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
	"reflect"
	"time"
)

type LongVideoLocal struct {
	Repo     *Repository
	Store    *data.Store
	Assets   *assets.Service
	Renderer interface {
		Profile(context.Context) (artboard.Profile, error)
		Render(context.Context, artboard.Request) (artboard.Result, error)
	}
	SourceArchiveBuilder ProductVisualSourceArchiveBuilder
}
type LongVideoCoverCandidateV1 struct {
	RunID         string                      `json:"runId"`
	AssetID       string                      `json:"assetId"`
	TakeID        string                      `json:"takeId"`
	FrameAssetID  string                      `json:"frameAssetId"`
	FrameTakeID   string                      `json:"frameTakeId"`
	CropAssetID   string                      `json:"cropAssetId"`
	CropTakeID    string                      `json:"cropTakeId"`
	SHA256        string                      `json:"sha256"`
	Bytes         int64                       `json:"bytes"`
	Width         int                         `json:"width"`
	Height        int                         `json:"height"`
	PlanDigest    string                      `json:"planDigest"`
	InputDigest   string                      `json:"inputDigest"`
	ProfileDigest string                      `json:"profileDigest"`
	DesignDigest  string                      `json:"designDigest"`
	Frame         media.LongVideoCoverFrameV1 `json:"frame"`
	Crop          media.LongVideoCoverCropV1  `json:"crop"`
}
type LongVideoCoverReceiptV1 struct {
	SchemaVersion    int                         `json:"schemaVersion"`
	Kind             string                      `json:"kind"`
	State            string                      `json:"state"`
	Scope            data.LongVideoMethodScopeV1 `json:"scope"`
	InvocationID     string                      `json:"invocationId"`
	OperationID      string                      `json:"operationId"`
	Plan             *LongVideoCoverPlanV1       `json:"plan,omitempty"`
	CanonicalRequest string                      `json:"canonicalRequest"`
	RequestHash      string                      `json:"requestHash"`
	RunID            string                      `json:"runId"`
	Revision         int64                       `json:"revision"`
	Code             string                      `json:"code"`
	Message          string                      `json:"message"`
	RecordedAt       *time.Time                  `json:"recordedAt,omitempty"`
	JobState         string                      `json:"jobState"`
	Candidate        *LongVideoCoverCandidateV1  `json:"candidate,omitempty"`
}

const longVideoCoverColumns = `j.operation_id::text,j.invocation_id,j.run_id,j.receipt,j.recorded_at,j.state,j.candidate`

func scanLongVideoCover(row pgx.Row) (out LongVideoCoverReceiptV1, e error) {
	var op, inv, run, state string
	var raw, candidate []byte
	var at time.Time
	if e = row.Scan(&op, &inv, &run, &raw, &at, &state, &candidate); e != nil {
		return
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "long-video-cover-admission" || out.State != "accepted" || out.Plan == nil || out.Plan.Validate() != nil || out.Plan.Request.OperationID != op || out.Plan.Request.InvocationID != inv || out.OperationID != op || out.InvocationID != inv || out.Scope != out.Plan.Scope || out.RunID != run || run != domain.LongVideoMethodID(op, "cover-run") || out.Revision != out.Plan.MethodRevision+1 || out.RecordedAt == nil || !out.RecordedAt.Equal(at) || out.Candidate != nil || out.JobState != "" || out.Code != "long_video_cover_accepted" {
		return out, invocationError("LONG_VIDEO_RECORD_UNVERIFIABLE", "原封面受理身份无法核对")
	}
	if out.CanonicalRequest != string(marshal(*out.Plan)) || out.RequestHash != imageHash([]byte(out.CanonicalRequest)) {
		return out, invocationError("LONG_VIDEO_RECORD_UNVERIFIABLE", "原封面完整请求不同")
	}
	switch state {
	case "queued", "running", "unknown", "cancelled":
		if len(candidate) > 0 {
			return out, invocationError("LONG_VIDEO_RECORD_UNVERIFIABLE", "未完成封面不能带成品")
		}
	case "delivered":
		var c LongVideoCoverCandidateV1
		if json.Unmarshal(candidate, &c) != nil || c.RunID != run || c.Bytes < 1 || c.Width != out.Plan.Width || c.Height != out.Plan.Height || c.PlanDigest != out.Plan.Digest || c.ProfileDigest != out.Plan.Profile.Digest {
			return out, invocationError("LONG_VIDEO_RECORD_UNVERIFIABLE", "实际封面候选与原计划不同")
		}
		for _, id := range []string{c.AssetID, c.TakeID, c.FrameAssetID, c.FrameTakeID, c.CropAssetID, c.CropTakeID} {
			if !domain.ValidID(id) {
				return out, invocationError("LONG_VIDEO_RECORD_UNVERIFIABLE", "实际封面素材身份缺失")
			}
		}
		for _, sum := range []string{c.SHA256, c.InputDigest, c.DesignDigest, c.Frame.SHA256, c.Crop.SHA256} {
			if !domain.ValidSHA256(sum) {
				return out, invocationError("LONG_VIDEO_RECORD_UNVERIFIABLE", "实际封面来源摘要缺失")
			}
		}
		out.Candidate = &c
	default:
		return out, invocationError("LONG_VIDEO_RECORD_UNVERIFIABLE", "原封面状态无法核验")
	}
	out.JobState = state
	return
}
func longVideoCoverScope(s Scope) data.LongVideoMethodScopeV1 {
	return data.LongVideoMethodScopeV1{WorkspaceID: s.WorkspaceID, ProjectID: s.ProjectID, BranchID: s.BranchID, ActorID: s.ActorID}
}
func longVideoCoverReadAuthority(ctx context.Context, tx pgx.Tx, scope Scope, inv string) error {
	if !domain.ValidID(inv) {
		return invocationError("LONG_VIDEO_COVER_INVALID", "需要原制作身份")
	}
	if e := readStoryOutlineAuthority(ctx, tx, scope, false); e != nil {
		return e
	}
	var actual data.LongVideoMethodScopeV1
	if e := tx.QueryRow(ctx, `SELECT workspace_id::text,project_id::text,branch_id::text,actor_id::text FROM long_video_method_admissions WHERE invocation_id=$1 AND state='accepted'`, inv).Scan(&actual.WorkspaceID, &actual.ProjectID, &actual.BranchID, &actual.ActorID); e != nil {
		return e
	}
	if actual != longVideoCoverScope(scope) {
		return pgx.ErrNoRows
	}
	return nil
}
func (s *LongVideoLocal) sourceContext(ctx context.Context) context.Context {
	return data.WithLongVideoMethodMediaVerifier(ctx, s.Repo.LongVideoMediaVerifier)
}
func (s *LongVideoLocal) Cover(ctx context.Context, scope Scope, inv, op string) (out LongVideoCoverReceiptV1, e error) {
	out = LongVideoCoverReceiptV1{SchemaVersion: 1, Kind: "long-video-cover-admission", State: "not_found", Scope: longVideoCoverScope(scope), InvocationID: inv, OperationID: op, Code: "long_video_cover_not_found", Message: "暂未读到原封面任务，请保留原身份查询"}
	if s == nil || s.Repo == nil || !domain.ValidID(op) {
		return out, invocationError("LONG_VIDEO_COVER_UNAVAILABLE", "封面服务或操作身份不可核对")
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return
	}
	defer tx.Rollback(ctx)
	if e = longVideoCoverReadAuthority(ctx, tx, scope, inv); e != nil {
		return
	}
	old, e := scanLongVideoCover(tx.QueryRow(ctx, `SELECT `+longVideoCoverColumns+` FROM long_video_method_cover_jobs j WHERE j.operation_id=$1`, op))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if old.Scope != out.Scope || old.InvocationID != inv {
		return out, pgx.ErrNoRows
	}
	return old, tx.Commit(ctx)
}
func (s *LongVideoLocal) PreviewCover(ctx context.Context, scope Scope, in LongVideoCoverRequestV1) (out LongVideoCoverPlanV1, e error) {
	if s == nil || s.Repo == nil || s.Renderer == nil {
		return out, invocationError("LONG_VIDEO_COVER_UNAVAILABLE", "固定封面渲染环境尚未配置")
	}
	if in.BranchID != scope.BranchID {
		return out, pgx.ErrNoRows
	}
	profile, e := s.Renderer.Profile(ctx)
	if e != nil {
		return out, e
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	return PreviewLongVideoCoverTx(s.sourceContext(ctx), tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID, Role: "editor"}, scope.ProjectID, in, profile, true)
}
func longVideoCoverDispatch(p LongVideoCoverPlanV1) ProductionDispatch {
	return ProductionDispatch{TaskID: p.DesignID, RunID: domain.LongVideoMethodID(p.Request.OperationID, "cover-run"), Generation: 1, ExecutionKind: "local-recipe", Domain: &ProductionDomainDispatchV1{SchemaVersion: 1, Kind: domain.LongVideoMethodProfileV1, InvocationID: p.Request.InvocationID, OperationID: p.Request.OperationID, ItemID: p.DesignID}}
}
func (s *LongVideoLocal) CreateCover(ctx context.Context, scope Scope, plan LongVideoCoverPlanV1) (out LongVideoCoverReceiptV1, e error) {
	if e = plan.Validate(); e != nil {
		return
	}
	if plan.Scope != longVideoCoverScope(scope) {
		return out, pgx.ErrNoRows
	}
	old, e := s.Cover(ctx, scope, plan.Request.InvocationID, plan.Request.OperationID)
	if e != nil {
		return out, e
	}
	canonical := string(marshal(plan))
	hash := imageHash([]byte(canonical))
	if old.State != "not_found" {
		if old.CanonicalRequest != canonical || old.RequestHash != hash {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原封面操作不能替换完整请求")
		}
		return old, nil
	}
	if s.Renderer == nil {
		return out, invocationError("LONG_VIDEO_COVER_UNAVAILABLE", "固定封面渲染环境尚未配置")
	}
	profile, e := s.Renderer.Profile(ctx)
	if e != nil {
		return out, e
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	for _, key := range []string{"production:" + plan.Request.InvocationID, "long-video-cover:" + plan.Request.OperationID} {
		if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, key); e != nil {
			return
		}
	}
	if e = longVideoCoverReadAuthority(ctx, tx, scope, plan.Request.InvocationID); e != nil {
		return
	}
	old, e = scanLongVideoCover(tx.QueryRow(ctx, `SELECT `+longVideoCoverColumns+` FROM long_video_method_cover_jobs j WHERE j.operation_id=$1`, plan.Request.OperationID))
	if e == nil {
		if old.CanonicalRequest != canonical || old.RequestHash != hash {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "同一封面操作有不同请求")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	actual, e := PreviewLongVideoCoverTx(s.sourceContext(ctx), tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID, Role: "editor"}, scope.ProjectID, plan.Request, profile, true)
	if e != nil {
		return out, e
	}
	if !reflect.DeepEqual(actual, plan) {
		return out, invocationError("LONG_VIDEO_COVER_CHANGED", "原片切口、构图或固定渲染环境已变化")
	}
	var pending bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM long_video_method_cover_jobs WHERE invocation_id=$1 AND variant_branch_id=$2 AND state IN('queued','running','unknown'))`, plan.Request.InvocationID, plan.Request.VariantBranchID).Scan(&pending); e != nil {
		return
	}
	if pending {
		return out, invocationError("LONG_VIDEO_COVER_PENDING", "请先核对这个短片版本的原封面任务")
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return
	}
	at = at.UTC()
	d := longVideoCoverDispatch(plan)
	run := Run{ID: d.RunID, SessionID: domain.LongVideoMethodID(plan.Request.InvocationID, "cover-session"), Scope: Scope{WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, BranchID: plan.Request.VariantBranchID, ActorID: scope.ActorID, ObjectIDs: []string{plan.DesignID}}, Goal: "制作实际原片选帧封面", Mode: "delegate", Modality: "local", State: Queued, Revision: 1, PlanRevision: 1, Budget: Budget{MaxSteps: 1, MaxOutputTokens: 1, MaxDurationSeconds: 180}, ProductionDomain: &ProductionDomainRunV1{SchemaVersion: 1, Kind: domain.LongVideoMethodProfileV1, InvocationID: plan.Request.InvocationID, OperationID: plan.Request.OperationID, ItemID: plan.DesignID, Generation: 1, SourceDigest: plan.Digest}}
	if e = insertProductionRun(ctx, tx, run); e != nil {
		return
	}
	out = LongVideoCoverReceiptV1{SchemaVersion: 1, Kind: "long-video-cover-admission", State: "accepted", Scope: plan.Scope, InvocationID: plan.Request.InvocationID, OperationID: plan.Request.OperationID, Plan: &plan, CanonicalRequest: canonical, RequestHash: hash, RunID: run.ID, Revision: plan.MethodRevision + 1, Code: "long_video_cover_accepted", Message: "原封面任务已受理，实际图片与原帧仍需独立核对", RecordedAt: &at}
	if _, e = tx.Exec(ctx, `INSERT INTO long_video_method_cover_jobs(operation_id,invocation_id,variant_branch_id,run_id,receipt,recorded_at,state)VALUES($1,$2,$3,$4,$5,$6,'queued')`, out.OperationID, out.InvocationID, plan.Request.VariantBranchID, out.RunID, marshal(out), at); e != nil {
		return
	}
	if _, e = tx.Exec(ctx, `UPDATE long_video_method_invocations SET revision=revision+1 WHERE invocation_id=$1`, out.InvocationID); e != nil {
		return
	}
	if _, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id)VALUES($1,$2,'signal',$3)`, out.InvocationID, "orafo-plan-"+out.InvocationID, out.OperationID); e != nil {
		return
	}
	if e = tx.Commit(ctx); e != nil {
		return
	}
	out.JobState = "queued"
	return out, nil
}
