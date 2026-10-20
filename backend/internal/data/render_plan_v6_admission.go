package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"time"
)

type RenderAdmissionRejectionV6 struct {
	Kind          string                `json:"kind"`
	SchemaVersion int                   `json:"schemaVersion"`
	State         string                `json:"state"`
	ID            string                `json:"id"`
	ActorID       string                `json:"actorId"`
	WorkspaceID   string                `json:"workspaceId"`
	ProjectID     string                `json:"projectId"`
	Request       RenderRequestIdentity `json:"request"`
	Code          string                `json:"code"`
	Message       string                `json:"message"`
	RecordedAt    string                `json:"recordedAt"`
}

func renderLockKeyV6(id string) (string, error) {
	if !ValidRenderIDV6(id) {
		return "", domain.E("invalid_argument", "V6请求身份须为规范UUID")
	}
	return "orafo:render-plan-v5:" + id, nil
}

// Only deterministic failures of a valid, already decoded V6 request qualify.
// Invalid JSON/identity, generic invalid_argument, readiness, dependency,
// timeout and uncertain database errors must retain an unknown outcome.
func renderRejectableV6(err error) (*domain.Error, bool) {
	var reason *domain.Error
	if !errors.As(err, &reason) {
		return nil, false
	}
	switch reason.Code {
	case "render_plan_changed", "render_plan_unsupported", "render_plan_limit", "source_changed",
		"picture_motion_invalid", "picture_motion_visual_required", "picture_motion_source_unsupported", "picture_motion_window_invalid", "picture_motion_budget_exceeded",
		"invalid_clip_visual", "invalid_audio_fades", "audio_fades_unsupported", "unsupported_timebase",
		"graphic_invalid", "graphic_duration_too_short", "graphic_anchor_review_required", "graphic_source_changed", "graphic_target_not_visible":
		return reason, true
	default:
		return nil, false
	}
}

func readRenderRejectionV6(ctx context.Context, q ProjectProductionQuery, p Principal, project, id string, request *RenderRequestIdentity, conflict bool) error {
	var actor, workspace, storedProject, storedHash, code, message, state string
	var raw []byte
	var created time.Time
	e := q.QueryRow(ctx, `SELECT actor_id::text,workspace_id::text,project_id::text,request_hash,request,state,code,message,created_at FROM render_plan_v6_admissions WHERE id=$1`, id).Scan(&actor, &workspace, &storedProject, &storedHash, &raw, &state, &code, &message, &created)
	if errors.Is(e, pgx.ErrNoRows) {
		if conflict {
			return checkRenderV6Identity(ctx, q, id, 6)
		}
		return nil
	}
	if e != nil {
		return e
	}
	if actor != p.UserID || workspace != p.WorkspaceID || storedProject != project {
		if conflict {
			return domain.E("idempotency_conflict", "原V6身份已用于另一份提交")
		}
		return domain.E("not_found", "未找到此账户的原V6提交")
	}
	var original RenderRequestIdentity
	if json.Unmarshal(raw, &original) != nil || validateRenderRequestV6(p, project, id, original, false) != nil || storedHash != renderRequestHashV6(actor, original) || state != "rejected" {
		return domain.E("render_plan_unavailable", "原V6拒绝记录无法完整核验")
	}
	if _, ok := renderRejectableV6(domain.E(code, message)); !ok {
		return domain.E("render_plan_unavailable", "原V6拒绝原因无法完整核验")
	}
	if request != nil && original != *request {
		return domain.E("idempotency_conflict", "原V6身份已用于不同请求")
	}
	decision := RenderAdmissionRejectionV6{Kind: RenderKindV6, SchemaVersion: 6, State: "rejected", ID: id, ActorID: actor, WorkspaceID: workspace, ProjectID: project, Request: original, Code: code, Message: message, RecordedAt: created.UTC().Format(time.RFC3339Nano)}
	out := domain.E("render_plan_rejected", "原V6请求已明确拒绝，可以重新预检并创建新的请求")
	out.Details = domain.Row{"renderAdmission": decision}
	return out
}

// Acceptance and rejection are mutually exclusive under the same canonical ID
// lock. A committed export always wins over a late deterministic compile error.
func (s *Store) RejectRenderPlanV6(ctx context.Context, p Principal, project, id string, request RenderRequestIdentity, cause error) (*ExistingRender, error) {
	reason, ok := renderRejectableV6(cause)
	if !ok {
		return nil, cause
	}
	if e := validateRenderRequestV6(p, project, id, request, true); e != nil {
		return nil, e
	}
	ctx, done := context.WithTimeout(ctx, 5*time.Second)
	defer done()
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	key, e := renderLockKeyV6(id)
	if e != nil {
		return nil, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, key); e != nil {
		return nil, e
	}
	var role string
	e = tx.QueryRow(ctx, `SELECT m.role FROM memberships m JOIN projects p ON p.workspace_id=m.workspace_id WHERE p.id=$1 AND p.workspace_id=$2 AND m.user_id=$3 AND m.disabled_at IS NULL FOR SHARE OF m`, project, p.WorkspaceID, p.UserID).Scan(&role)
	if e != nil || !editRole(role) {
		return nil, domain.E("forbidden", "记录V6结果前当前编辑权限已失效")
	}
	prior, e := readRenderV6(ctx, tx, p, project, id, true)
	if e != nil {
		return nil, e
	}
	if prior != nil {
		if prior.options.RequestIdentity != request {
			return nil, domain.E("idempotency_conflict", "原V6身份已用于不同请求")
		}
		return &prior.existing, nil
	}
	if e = readRenderRejectionV6(ctx, tx, p, project, id, &request, true); e != nil {
		return nil, e
	}
	raw, e := json.Marshal(request)
	if e != nil {
		return nil, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO render_plan_v6_admissions(id,workspace_id,project_id,actor_id,request_hash,request,code,message) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, id, p.WorkspaceID, project, p.UserID, renderRequestHashV6(p.UserID, request), raw, reason.Code, reason.Message); e != nil {
		return nil, e
	}
	result := readRenderRejectionV6(ctx, tx, p, project, id, &request, true)
	var de *domain.Error
	if !errors.As(result, &de) || de.Code != "render_plan_rejected" {
		return nil, domain.E("render_plan_unavailable", "拒绝记录尚无法完整核验")
	}
	if e = tx.Commit(ctx); e != nil {
		return nil, e
	}
	return nil, result
}
