package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"time"
)

// RecheckRenderPlan is deliberately a current read, never the old snapshot's
// repeatable-read transaction. Preview caches are not authority or permission.
func (s *Store) RecheckRenderPlan(ctx context.Context, p Principal, v domain.RenderScope) error {
	if p.WorkspaceID != v.WorkspaceID {
		return domain.E("not_found", "项目不存在或无权访问")
	}
	if e := s.CheckProject(ctx, p, v.ProjectID); e != nil {
		return e
	}
	var projectRevision, branchRevision, timelineRevision int64
	var timeline string
	e := s.Pool.QueryRow(ctx, `SELECT p.revision,b.revision,t.id::text,t.revision FROM projects p JOIN branches b ON b.project_id=p.id AND b.id=$2 JOIN timelines t ON t.id=b.timeline_id AND t.branch_id=b.id WHERE p.id=$1 AND p.workspace_id=$3`, v.ProjectID, v.BranchID, p.WorkspaceID).Scan(&projectRevision, &branchRevision, &timeline, &timelineRevision)
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.E("not_found", "方案或时间线不存在")
	}
	if e != nil {
		return e
	}
	if projectRevision != v.ProjectRevision || branchRevision != v.BranchHeadRevision || timeline != v.TimelineID || timelineRevision != v.TimelineRevision {
		return domain.E("render_plan_changed", "作品或方案已变化，请重新读取计划；没有自动更换预览")
	}
	return s.CheckProject(ctx, p, v.ProjectID)
}

type RenderRequestIdentity struct {
	BranchID           string `json:"branchId"`
	Mode               string `json:"mode"`
	Width              int    `json:"width"`
	Height             int    `json:"height"`
	ExpectedPlanDigest string `json:"expectedPlanDigest,omitempty"`
}
type StoredRenderOptions struct {
	SchemaVersion   int                   `json:"schemaVersion"`
	Mode            string                `json:"mode"`
	Width           int                   `json:"width"`
	Height          int                   `json:"height"`
	RequestIdentity RenderRequestIdentity `json:"requestIdentity"`
	RenderPlan      domain.RenderPlan     `json:"renderPlan"`
}
type ExistingRender struct {
	ID               string `json:"id"`
	State            string `json:"status"`
	BranchID         string `json:"branchId"`
	SnapshotRevision int64  `json:"snapshotRevision"`
	PlanDigest       string `json:"planDigest,omitempty"`
}

func (s *Store) FindRenderRequest(ctx context.Context, p Principal, project, id string, request RenderRequestIdentity) (*ExistingRender, error) {
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	var actor string
	var options, snapshot []byte
	out := &ExistingRender{ID: id}
	e := s.Pool.QueryRow(ctx, `SELECT actor_id::text,state,options,snapshot FROM media_exports WHERE id=$1 AND project_id=$2 AND workspace_id=$3`, id, project, p.WorkspaceID).Scan(&actor, &out.State, &options, &snapshot)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, checkRenderV6Identity(ctx, s.Pool, id, 2)
	}
	if e != nil {
		return nil, e
	}
	if actor != p.UserID {
		return nil, domain.E("idempotency_conflict", "导出身份属于另一位提交者")
	}
	var opt StoredRenderOptions
	var snap domain.Snapshot
	if json.Unmarshal(options, &opt) != nil || json.Unmarshal(snapshot, &snap) != nil {
		return nil, domain.E("render_plan_unavailable", "原导出身份无法完整读取")
	}
	out.BranchID = snap.Project.BranchID
	out.SnapshotRevision = snap.Project.Revision
	if opt.SchemaVersion == 2 {
		if opt.RequestIdentity != request {
			return nil, domain.E("idempotency_conflict", "同一导出身份的请求不同")
		}
		out.PlanDigest = opt.RenderPlan.PlanDigest
	} else if opt.SchemaVersion != 0 || request.ExpectedPlanDigest != "" || request.BranchID != snap.Project.BranchID || request.Mode != opt.Mode || request.Width != opt.Width || request.Height != opt.Height {
		return nil, domain.E("idempotency_conflict", "旧导出身份已绑定另一份输入")
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	return out, nil
}

func (s *Store) AcceptRenderPlan(ctx context.Context, p Principal, id string, snap domain.Snapshot, plan domain.RenderPlan, request RenderRequestIdentity) (ExistingRender, error) {
	var out ExistingRender
	digest, digestErr := domain.RenderSnapshotDigest(snap)
	if digestErr != nil || domain.ValidateLegacyRenderAudioSnapshot(snap) != nil || !domain.ValidID(id) || domain.ValidateRenderPlanIdentity(plan) != nil || plan.Scope.SnapshotDigest != digest || plan.Scope.WorkspaceID != p.WorkspaceID || request.BranchID != plan.Scope.BranchID {
		return out, domain.E("render_plan_unsupported", "计划与固定快照身份不一致")
	}
	if request.ExpectedPlanDigest != "" && request.ExpectedPlanDigest != plan.PlanDigest {
		return out, domain.E("render_plan_changed", "预览计划已失效，未创建导出")
	}
	if request.Mode != plan.Output.Mode || request.Width != plan.Output.Width || request.Height != plan.Output.Height {
		return out, domain.E("render_plan_unsupported", "导出请求与计划输出不一致")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = CheckProjectProductionAllowedTx(ctx, tx, p.WorkspaceID, plan.Scope.ProjectID); e != nil {
		return out, e
	}
	var role string
	e = tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, p.WorkspaceID, p.UserID).Scan(&role)
	if e != nil || (role != "owner" && role != "editor") || p.TokenScope == "read" {
		return out, domain.E("forbidden", "导出接纳前编辑权限已失效")
	}
	var revision int64
	if e = tx.QueryRow(ctx, `SELECT revision FROM branches WHERE id=$1 AND project_id=$2 FOR SHARE`, plan.Scope.BranchID, plan.Scope.ProjectID).Scan(&revision); e != nil {
		return out, e
	}
	if revision != plan.Scope.BranchHeadRevision {
		return out, domain.E("render_plan_changed", "方案已变化，未创建导出")
	}
	fresh, e := snapshot(ctx, tx, plan.Scope.ProjectID, plan.Scope.BranchID)
	if e != nil {
		return out, e
	}
	freshDigest, digestErr := domain.RenderSnapshotDigest(fresh)
	if digestErr != nil || freshDigest != plan.Scope.SnapshotDigest {
		return out, domain.E("render_plan_changed", "作品已变化，未创建导出")
	}
	opt := StoredRenderOptions{SchemaVersion: 2, Mode: request.Mode, Width: request.Width, Height: request.Height, RequestIdentity: request, RenderPlan: plan}
	sb, e := json.Marshal(snap)
	if e != nil {
		return out, e
	}
	ob, e := json.Marshal(opt)
	if e != nil {
		return out, e
	}
	hash := domain.RenderDigest(struct {
		Actor   string
		Request RenderRequestIdentity
		Plan    string
	}{p.UserID, request, plan.PlanDigest})
	_, e = tx.Exec(ctx, `INSERT INTO media_exports(id,workspace_id,project_id,actor_id,request_hash,snapshot,options,state) VALUES($1,$2,$3,$4,$5,$6,$7,'queued') ON CONFLICT(id) DO NOTHING`, id, p.WorkspaceID, plan.Scope.ProjectID, p.UserID, hash, sb, ob)
	if e != nil {
		return out, e
	}
	var prior string
	e = tx.QueryRow(ctx, `SELECT request_hash,state FROM media_exports WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND actor_id=$4`, id, p.WorkspaceID, plan.Scope.ProjectID, p.UserID).Scan(&prior, &out.State)
	if e != nil || prior != hash {
		return out, domain.E("idempotency_conflict", "导出身份已用于不同计划")
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	out.ID = id
	out.BranchID = plan.Scope.BranchID
	out.SnapshotRevision = plan.Scope.ProjectRevision
	out.PlanDigest = plan.PlanDigest
	return out, nil
}
