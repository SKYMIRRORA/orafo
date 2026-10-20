package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"time"
)

const RenderKindV6 = "render-plan-v6"

type StoredRenderOptionsV6 struct {
	Kind            string                `json:"kind"`
	SchemaVersion   int                   `json:"schemaVersion"`
	Mode            string                `json:"mode"`
	Width           int                   `json:"width"`
	Height          int                   `json:"height"`
	RequestIdentity RenderRequestIdentity `json:"requestIdentity"`
	RenderPlan      domain.RenderPlanV6   `json:"renderPlan"`
}
type RenderCancelRequestV6 struct {
	ActorID            string `json:"actorId"`
	WorkspaceID        string `json:"workspaceId"`
	BranchID           string `json:"branchId"`
	ExpectedPlanDigest string `json:"expectedPlanDigest"`
}

func ValidRenderIDV6(id string) bool { u, e := uuid.Parse(id); return e == nil && u.String() == id }
func renderRequestHashV6(actor string, r RenderRequestIdentity) string {
	return domain.RenderDigest(struct {
		Kind    string
		Actor   string
		Request RenderRequestIdentity
	}{RenderKindV6, actor, r})
}
func validateRenderRequestV6(p Principal, project, id string, r RenderRequestIdentity, write bool) error {
	for _, v := range []string{p.UserID, p.WorkspaceID, project, id, r.BranchID} {
		if !ValidRenderIDV6(v) {
			return domain.E("invalid_argument", "V6导出需要规范UUID固定身份")
		}
	}
	if !domain.ValidSHA256(r.ExpectedPlanDigest) || (r.Mode != "final" && r.Mode != "animatic") || r.Width < 160 || r.Height < 160 || r.Width > 3840 || r.Height > 2160 || r.Width%2 != 0 || r.Height%2 != 0 {
		return domain.E("invalid_argument", "V6导出请求参数无效")
	}
	if write && !CanEdit(p) {
		return domain.E("forbidden", "需要当前编辑权限")
	}
	return nil
}
func validateStoredRenderV6(snap domain.Snapshot, opt StoredRenderOptionsV6) error {
	p, r := opt.RenderPlan, opt.RequestIdentity
	if opt.Kind != RenderKindV6 || opt.SchemaVersion != 6 || (opt.Mode != "final" && opt.Mode != "animatic") || opt.Width != p.Output.Width || opt.Height != p.Output.Height || opt.Mode != p.Output.Mode || r.BranchID != p.Scope.BranchID || r.Mode != p.Output.Mode || r.Width != p.Output.Width || r.Height != p.Output.Height || r.ExpectedPlanDigest != p.PlanDigest || domain.ValidateRenderPlanIdentityV6(p) != nil || domain.ValidateRenderSnapshotV6(snap, p) != nil || validateRenderSourceProjectionV6(snap, p) != nil {
		return domain.E("render_plan_unavailable", "V6固定快照、来源和计划身份不一致")
	}
	return nil
}

type renderRecordV6 struct {
	existing                                            ExistingRender
	options                                             StoredRenderOptionsV6
	snapshot                                            domain.Snapshot
	actor, workspace, project, hash, assetID, errorText string
	report                                              []byte
}

func readRenderV6(ctx context.Context, q ProjectProductionQuery, p Principal, project, id string, conflict bool) (*renderRecordV6, error) {
	v := &renderRecordV6{existing: ExistingRender{ID: id}}
	var ob, sb []byte
	e := q.QueryRow(ctx, `SELECT workspace_id,project_id,actor_id,request_hash,state,snapshot,options,COALESCE(asset_id::text,''),error,COALESCE(report,'{}'::jsonb) FROM media_exports WHERE id=$1`, id).Scan(&v.workspace, &v.project, &v.actor, &v.hash, &v.existing.State, &sb, &ob, &v.assetID, &v.errorText, &v.report)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	mismatch := func() (*renderRecordV6, error) {
		if conflict {
			return nil, domain.E("idempotency_conflict", "原导出身份属于另一份提交")
		}
		return nil, domain.E("not_found", "找不到当前账户的V6导出")
	}
	if v.actor != p.UserID || v.workspace != p.WorkspaceID || v.project != project || json.Unmarshal(ob, &v.options) != nil || v.options.Kind != RenderKindV6 || v.options.SchemaVersion != 6 {
		return mismatch()
	}
	v.snapshot, e = domain.DecodeRenderSnapshot(sb)
	if e != nil || validateStoredRenderV6(v.snapshot, v.options) != nil || v.options.RenderPlan.Scope.ProjectID != project || v.options.RenderPlan.Scope.WorkspaceID != p.WorkspaceID || v.hash != renderRequestHashV6(v.actor, v.options.RequestIdentity) {
		return nil, domain.E("render_plan_unavailable", "V6原提交记录无法完整核验")
	}
	switch v.existing.State {
	case "queued", "running", "succeeded", "failed", "cancelled":
	default:
		return nil, domain.E("render_plan_unavailable", "V6导出状态无效")
	}
	v.existing.BranchID = v.options.RenderPlan.Scope.BranchID
	v.existing.SnapshotRevision = v.options.RenderPlan.Scope.ProjectRevision
	v.existing.PlanDigest = v.options.RenderPlan.PlanDigest
	return v, nil
}
func (s *Store) FindRenderRequestV6(ctx context.Context, p Principal, project, id string, r RenderRequestIdentity) (*ExistingRender, error) {
	if e := validateRenderRequestV6(p, project, id, r, true); e != nil {
		return nil, e
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	v, e := readRenderV6(ctx, s.Pool, p, project, id, true)
	if e != nil {
		return nil, e
	}
	if v == nil {
		result := readRenderRejectionV6(ctx, s.Pool, p, project, id, &r, true)
		if e = s.CheckProject(ctx, p, project); e != nil {
			return nil, e
		}
		return nil, result
	}
	if v.options.RequestIdentity != r {
		return nil, domain.E("idempotency_conflict", "同一V6导出身份的原请求不同")
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	return &v.existing, nil
}
func (s *Store) AcceptRenderPlanV6(ctx context.Context, p Principal, id string, snap domain.Snapshot, plan domain.RenderPlanV6, r RenderRequestIdentity) (ExistingRender, error) {
	var zero ExistingRender
	project := plan.Scope.ProjectID
	if e := validateRenderRequestV6(p, project, id, r, true); e != nil {
		return zero, e
	}
	ctx, done := context.WithTimeout(ctx, 10*time.Second)
	defer done()
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return zero, e
	}
	defer tx.Rollback(ctx)
	key, e := renderLockKeyV6(id)
	if e != nil {
		return zero, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, key); e != nil {
		return zero, e
	}
	var role string
	e = tx.QueryRow(ctx, `SELECT m.role FROM memberships m JOIN projects p ON p.workspace_id=m.workspace_id WHERE p.id=$1 AND p.workspace_id=$2 AND m.user_id=$3 AND m.disabled_at IS NULL FOR SHARE OF m`, project, p.WorkspaceID, p.UserID).Scan(&role)
	if e != nil || !editRole(role) {
		return zero, domain.E("forbidden", "V6接纳前当前编辑权限失效")
	}
	prior, e := readRenderV6(ctx, tx, p, project, id, true)
	if e != nil {
		return zero, e
	}
	if prior != nil {
		if prior.options.RequestIdentity != r {
			return zero, domain.E("idempotency_conflict", "同一V6身份已用于其他请求")
		}
		return prior.existing, nil
	}
	if e = readRenderRejectionV6(ctx, tx, p, project, id, &r, true); e != nil {
		return zero, e
	}
	opt := StoredRenderOptionsV6{Kind: RenderKindV6, SchemaVersion: 6, Mode: r.Mode, Width: r.Width, Height: r.Height, RequestIdentity: r, RenderPlan: plan}
	if validateStoredRenderV6(snap, opt) != nil || plan.Scope.WorkspaceID != p.WorkspaceID {
		return zero, domain.E("render_plan_changed", "固定V6请求与计划不一致")
	}
	if e = CheckProjectProductionAllowedTx(ctx, tx, p.WorkspaceID, project); e != nil {
		return zero, e
	}
	var revision int64
	if e = tx.QueryRow(ctx, `SELECT revision FROM branches WHERE id=$1 AND project_id=$2 FOR SHARE`, r.BranchID, project).Scan(&revision); e != nil {
		return zero, e
	}
	if revision != plan.Scope.BranchHeadRevision {
		return zero, domain.E("render_plan_changed", "方案已变化，未创建V6导出")
	}
	fresh, e := snapshot(ctx, tx, project, r.BranchID)
	if e != nil {
		return zero, e
	}
	digest, e := domain.RenderSnapshotDigest(fresh)
	if e != nil || digest != plan.Scope.SnapshotDigest {
		return zero, domain.E("render_plan_changed", "作品已变化，未创建V6导出")
	}
	sb, e := json.Marshal(snap)
	if e != nil {
		return zero, e
	}
	ob, e := json.Marshal(opt)
	if e != nil {
		return zero, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO media_exports(id,workspace_id,project_id,actor_id,request_hash,snapshot,options,state) VALUES($1,$2,$3,$4,$5,$6,$7,'queued') ON CONFLICT(id) DO NOTHING`, id, p.WorkspaceID, project, p.UserID, renderRequestHashV6(p.UserID, r), sb, ob)
	if e != nil {
		return zero, e
	}
	accepted, e := readRenderV6(ctx, tx, p, project, id, true)
	if e != nil {
		return zero, e
	}
	if accepted == nil || accepted.options.RequestIdentity != r {
		return zero, domain.E("idempotency_conflict", "导出身份已用于其他请求")
	}
	if e = tx.Commit(ctx); e != nil {
		return zero, e
	}
	return accepted.existing, nil
}
func renderReceiptV6(ctx context.Context, q ProjectProductionQuery, v *renderRecordV6) (domain.Row, error) {
	out := domain.DecodeRow(v.existing)
	out["kind"] = RenderKindV6
	out["schemaVersion"] = 6
	out["actorId"] = v.actor
	out["workspaceId"] = v.workspace
	out["projectId"] = v.project
	out["request"] = v.options.RequestIdentity
	out["error"] = v.errorText
	out["report"] = nil
	if v.existing.State == "succeeded" {
		var sha, mime string
		var size, duration int64
		var width, height int
		e := q.QueryRow(ctx, `SELECT sha256,size,mime_type,duration_ms,COALESCE(width,0),COALESCE(height,0) FROM assets WHERE id=$1 AND project_id=$2 AND workspace_id=$3`, v.assetID, v.project, v.workspace).Scan(&sha, &size, &mime, &duration, &width, &height)
		o := v.options.RenderPlan.Output
		if e != nil || mime != "video/mp4" || duration != o.OutputDurationTick || width != o.Width || height != o.Height || ValidateRenderReportV6(v.options.RenderPlan, v.report, sha, size) != nil {
			return nil, domain.E("render_plan_unavailable", "V6成功产物的资产和报告无法完整核验")
		}
		out["assetId"] = v.assetID
		out["url"] = "/api/v1/assets/" + v.assetID + "/file"
		out["report"] = json.RawMessage(v.report)
	}
	return out, nil
}
func (s *Store) RenderReceiptV6(ctx context.Context, p Principal, project, id string) (domain.Row, error) {
	for _, v := range []string{p.UserID, p.WorkspaceID, project, id} {
		if !ValidRenderIDV6(v) {
			return nil, domain.E("invalid_argument", "V6导出身份无效")
		}
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	v, e := readRenderV6(ctx, s.Pool, p, project, id, false)
	if e != nil {
		return nil, e
	}
	if v == nil {
		result := readRenderRejectionV6(ctx, s.Pool, p, project, id, nil, false)
		if e = s.CheckProject(ctx, p, project); e != nil {
			return nil, e
		}
		if result != nil {
			return nil, result
		}
		return nil, domain.E("not_found", "暂未查到原V6导出")
	}
	out, e := renderReceiptV6(ctx, s.Pool, v)
	if e != nil {
		return nil, e
	}
	return out, s.CheckProject(ctx, p, project)
}
func (s *Store) CancelRenderV6(ctx context.Context, p Principal, project, id string, r RenderCancelRequestV6) (domain.Row, error) {
	if !CanEdit(p) {
		return nil, domain.E("forbidden", "取消需要编辑权限")
	}
	for _, v := range []string{project, id, r.ActorID, r.WorkspaceID, r.BranchID} {
		if !ValidRenderIDV6(v) {
			return nil, domain.E("invalid_argument", "取消需要原V6身份")
		}
	}
	if r.ActorID != p.UserID || r.WorkspaceID != p.WorkspaceID {
		return nil, domain.E("scope_mismatch", "取消主体已变化")
	}
	if !domain.ValidSHA256(r.ExpectedPlanDigest) {
		return nil, domain.E("invalid_argument", "取消需要原V6计划摘要")
	}
	ctx, done := context.WithTimeout(ctx, 5*time.Second)
	defer done()
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	var role string
	e = tx.QueryRow(ctx, `SELECT m.role FROM memberships m JOIN projects p ON p.workspace_id=m.workspace_id WHERE p.id=$1 AND p.workspace_id=$2 AND m.user_id=$3 AND m.disabled_at IS NULL FOR SHARE OF m`, project, p.WorkspaceID, p.UserID).Scan(&role)
	if e != nil || !editRole(role) {
		return nil, domain.E("forbidden", "取消前当前权限已失效")
	}
	var locked string
	e = tx.QueryRow(ctx, `SELECT id FROM media_exports WHERE id=$1 FOR UPDATE`, id).Scan(&locked)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, domain.E("not_found", "暂未找到原V6导出")
	}
	if e != nil {
		return nil, e
	}
	v, e := readRenderV6(ctx, tx, p, project, id, false)
	if e != nil {
		return nil, e
	}
	if v == nil {
		return nil, domain.E("not_found", "暂未找到原V6导出")
	}
	if v.existing.BranchID != r.BranchID || v.existing.PlanDigest != r.ExpectedPlanDigest {
		return nil, domain.E("idempotency_conflict", "取消与原V6计划不一致")
	}
	if v.existing.State == "queued" || v.existing.State == "running" {
		_, e = tx.Exec(ctx, `UPDATE media_exports SET state='cancelled',error='',updated_at=now() WHERE id=$1`, id)
		if e != nil {
			return nil, e
		}
		v.existing.State = "cancelled"
		v.errorText = ""
	}
	out, e := renderReceiptV6(ctx, tx, v)
	if e != nil {
		return nil, e
	}
	if e = tx.Commit(ctx); e != nil {
		return nil, e
	}
	return out, nil
}
