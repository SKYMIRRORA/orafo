package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// FixedRenderSubtitleSnapshot never reads the current branch's caption rows.
// Current membership is checked before and after decoding the original actor's
// succeeded export. Source-anchor review uses the frozen transcript/usage set.
func (s *Store) FixedRenderSubtitleSnapshot(ctx context.Context, p Principal, project, id, branch, digest string) (domain.Snapshot, error) {
	var zero domain.Snapshot
	for _, v := range []string{project, id, branch} {
		if !ValidRenderIDV5(v) {
			return zero, domain.E("invalid_argument", "固定字幕需要准确导出与方案身份")
		}
	}
	if !domain.ValidSHA256(digest) {
		return zero, domain.E("invalid_argument", "固定字幕需要原计划摘要")
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return zero, e
	}
	var actor, state string
	var ob, sb []byte
	e := s.Pool.QueryRow(ctx, `SELECT actor_id::text,state,options,snapshot FROM media_exports WHERE id=$1 AND workspace_id=$2 AND project_id=$3`, id, p.WorkspaceID, project).Scan(&actor, &state, &ob, &sb)
	if errors.Is(e, pgx.ErrNoRows) || e == nil && actor != p.UserID {
		return zero, domain.E("not_found", "找不到当前账户的固定成片")
	}
	if e != nil {
		return zero, e
	}
	if state != "succeeded" {
		return zero, domain.E("render_not_ready", "固定成片尚未完成，未提供配套字幕")
	}
	snap, e := domain.DecodeRenderSnapshot(sb)
	if e != nil {
		return zero, domain.E("render_plan_unavailable", "固定成片快照无法读取")
	}
	var opt struct {
		SchemaVersion int             `json:"schemaVersion"`
		RenderPlan    json.RawMessage `json:"renderPlan"`
	}
	if json.Unmarshal(ob, &opt) != nil {
		return zero, domain.E("render_plan_unavailable", "固定计划无法读取")
	}
	var scope domain.RenderScope
	var actualDigest string
	switch opt.SchemaVersion {
	case 2:
		var pin domain.RenderPlan
		e = json.Unmarshal(opt.RenderPlan, &pin)
		if e == nil {
			e = domain.ValidateRenderPlanIdentity(pin)
		}
		scope, actualDigest = pin.Scope, pin.PlanDigest
	case 3:
		var pin domain.RenderPlanV3
		e = json.Unmarshal(opt.RenderPlan, &pin)
		if e == nil {
			e = domain.ValidateRenderPlanIdentityV3(pin)
		}
		if e == nil {
			e = domain.ValidateRenderVisualSnapshotV3(snap, pin)
		}
		scope, actualDigest = pin.Scope, pin.PlanDigest
	case 4:
		var pin domain.RenderPlanV4
		e = json.Unmarshal(opt.RenderPlan, &pin)
		if e == nil {
			e = domain.ValidateRenderPlanIdentityV4(pin)
		}
		if e == nil {
			e = domain.ValidateRenderSnapshotV4(snap, pin)
		}
		scope, actualDigest = pin.Scope, pin.PlanDigest
	case 5:
		var pin domain.RenderPlanV5
		e = json.Unmarshal(opt.RenderPlan, &pin)
		if e == nil {
			e = domain.ValidateRenderPlanIdentityV5(pin)
		}
		if e == nil {
			e = domain.ValidateRenderSnapshotV5(snap, pin)
		}
		scope, actualDigest = pin.Scope, pin.PlanDigest
	default:
		return zero, domain.E("render_plan_unsupported", "此字幕入口只支持固定V2至V5成片")
	}
	if e != nil {
		return zero, domain.E("render_plan_unavailable", "固定成片的完整计划无法核验")
	}
	if scope.ProjectID != project || scope.WorkspaceID != p.WorkspaceID || scope.BranchID != branch || actualDigest != digest {
		return zero, domain.E("idempotency_conflict", "字幕请求与原成片方案或摘要不同")
	}
	snapshotDigest, e := domain.RenderSnapshotDigest(snap)
	if e != nil || snapshotDigest != scope.SnapshotDigest || snap.Project.ID != project || snap.Project.WorkspaceID != p.WorkspaceID || snap.Project.BranchID != branch {
		return zero, domain.E("render_plan_unavailable", "字幕快照与原成片不一致")
	}
	if e = ValidateCaptionSources(snap); e != nil {
		return zero, e
	}
	return snap, s.CheckProject(ctx, p, project)
}
