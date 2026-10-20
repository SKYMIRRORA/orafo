package data

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type RenderCancelRequest struct {
	SchemaVersion      int    `json:"schemaVersion"`
	ActorID            string `json:"actorId"`
	WorkspaceID        string `json:"workspaceId"`
	BranchID           string `json:"branchId"`
	ExpectedPlanDigest string `json:"expectedPlanDigest"`
}

// The same media_exports row lock is held by finishRenderPublication. Cancel
// wins before publication or preserves an already terminal result. It does not
// promise to interrupt FFmpeg's process before its next activity checkpoint.
func (s *Store) CancelLegacyRender(ctx context.Context, p Principal, project, id string, r RenderCancelRequest) (ExistingRender, error) {
	var out ExistingRender
	if !CanEdit(p) {
		return out, domain.E("forbidden", "取消需要编辑权限")
	}
	for _, v := range []string{project, id, r.ActorID, r.WorkspaceID, r.BranchID} {
		if !ValidRenderIDV5(v) {
			return out, domain.E("invalid_argument", "取消需要原导出身份")
		}
	}
	if r.ActorID != p.UserID || r.WorkspaceID != p.WorkspaceID || !domain.ValidSHA256(r.ExpectedPlanDigest) {
		return out, domain.E("scope_mismatch", "取消主体或原计划摘要不匹配")
	}
	if r.SchemaVersion != 2 && r.SchemaVersion != 3 && r.SchemaVersion != 4 {
		return out, domain.E("render_plan_unsupported", "此取消入口只接受V2/V3/V4固定计划")
	}
	ctx, done := context.WithTimeout(ctx, 5*time.Second)
	defer done()
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	var role string
	e = tx.QueryRow(ctx, `SELECT m.role FROM memberships m JOIN projects p ON p.workspace_id=m.workspace_id WHERE p.id=$1 AND p.workspace_id=$2 AND m.user_id=$3 AND m.disabled_at IS NULL FOR SHARE OF m`, project, p.WorkspaceID, p.UserID).Scan(&role)
	if e != nil || !editRole(role) {
		return out, domain.E("forbidden", "取消前当前权限已失效")
	}
	var actor string
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT actor_id::text,state,options FROM media_exports WHERE id=$1 AND workspace_id=$2 AND project_id=$3 FOR UPDATE`, id, p.WorkspaceID, project).Scan(&actor, &out.State, &raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "暂未找到原导出")
	}
	if e != nil {
		return out, e
	}
	var opt struct {
		SchemaVersion int             `json:"schemaVersion"`
		RenderPlan    json.RawMessage `json:"renderPlan"`
	}
	if json.Unmarshal(raw, &opt) != nil || opt.SchemaVersion != r.SchemaVersion {
		return out, domain.E("idempotency_conflict", "取消计划版本与原导出不同")
	}
	var scope domain.RenderScope
	var digest string
	switch opt.SchemaVersion {
	case 2:
		var pin domain.RenderPlan
		e = json.Unmarshal(opt.RenderPlan, &pin)
		if e == nil {
			e = domain.ValidateRenderPlanIdentity(pin)
		}
		scope, digest = pin.Scope, pin.PlanDigest
	case 3:
		var pin domain.RenderPlanV3
		e = json.Unmarshal(opt.RenderPlan, &pin)
		if e == nil {
			e = domain.ValidateRenderPlanIdentityV3(pin)
		}
		scope, digest = pin.Scope, pin.PlanDigest
	case 4:
		var pin domain.RenderPlanV4
		e = json.Unmarshal(opt.RenderPlan, &pin)
		if e == nil {
			e = domain.ValidateRenderPlanIdentityV4(pin)
		}
		scope, digest = pin.Scope, pin.PlanDigest
	}
	if e != nil {
		return out, domain.E("render_plan_unsupported", "原固定计划无法完整核验")
	}
	if actor != p.UserID || scope.ProjectID != project || scope.WorkspaceID != p.WorkspaceID || scope.BranchID != r.BranchID || digest != r.ExpectedPlanDigest {
		return out, domain.E("idempotency_conflict", "取消与原主体、方案或计划不同")
	}
	if out.State == "queued" || out.State == "running" {
		if _, e = tx.Exec(ctx, `UPDATE media_exports SET state='cancelled',error='',updated_at=now() WHERE id=$1`, id); e != nil {
			return out, e
		}
		out.State = "cancelled"
	}
	out.ID, out.BranchID, out.PlanDigest, out.SnapshotRevision = id, scope.BranchID, digest, scope.ProjectRevision
	return out, tx.Commit(ctx)
}
