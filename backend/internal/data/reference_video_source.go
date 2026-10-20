package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Read actual current rows. Asset policy/availability is additionally resolved
// through the ordinary SnapshotBranch and Asset service before bytes are used.
func ReferenceVideoSourceTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch, entity, take string, lock bool) (domain.ReferenceVideoSourceV1, error) {
	out := domain.ReferenceVideoSourceV1{ActorID: p.UserID, WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, EntityID: entity, TakeID: take}
	suffix := ""
	if lock {
		suffix = " FOR SHARE OF e,t,a"
	}
	e := tx.QueryRow(ctx, `SELECT e.revision,t.revision,a.id::text,a.sha256,a.size,a.mime_type FROM creative_entities e JOIN takes t ON t.entity_id=e.id AND t.branch_id=e.branch_id JOIN assets a ON a.id=t.asset_id AND a.workspace_id=e.workspace_id AND a.project_id=e.project_id JOIN memberships m ON m.workspace_id=e.workspace_id AND m.user_id=$1 AND m.disabled_at IS NULL JOIN projects p ON p.id=e.project_id WHERE e.workspace_id=$2 AND e.project_id=$3 AND e.branch_id=$4 AND e.id=$5 AND t.id=$6 AND p.status<>'archived'`+suffix, p.UserID, p.WorkspaceID, project, branch, entity, take).Scan(&out.EntityRevision, &out.TakeRevision, &out.AssetID, &out.SHA256, &out.Size, &out.MIMEType)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("reference_video_source_changed", "原视频对象、Take或读取权限已变化")
	}
	if e != nil {
		return out, e
	}
	return out, out.Validate()
}
func ValidateReferenceVideoSourceTx(ctx context.Context, tx pgx.Tx, p Principal, pin domain.ReferenceVideoSourceV1, lock bool) error {
	if pin.ActorID != p.UserID || pin.WorkspaceID != p.WorkspaceID {
		return domain.E("forbidden", "来源身份不属于当前调用者")
	}
	actual, e := ReferenceVideoSourceTx(ctx, tx, p, pin.ProjectID, pin.BranchID, pin.EntityID, pin.TakeID, lock)
	if e != nil {
		return e
	}
	a, _ := json.Marshal(actual)
	b, _ := json.Marshal(pin)
	if string(a) != string(b) {
		return domain.E("reference_video_source_changed", "固定原视频版本或字节声明已变化")
	}
	return nil
}
func (s *Store) ReferenceVideoSource(ctx context.Context, p Principal, project string, selection domain.ReferenceVideoSourceSelectionV1) (domain.ReferenceVideoSourceV1, error) {
	var out domain.ReferenceVideoSourceV1
	if e := selection.Validate(); e != nil {
		return out, e
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	if _, e := s.SnapshotBranch(ctx, p, project, selection.BranchID); e != nil {
		return out, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	out, e = ReferenceVideoSourceTx(ctx, tx, p, project, selection.BranchID, selection.EntityID, selection.TakeID, false)
	if e != nil {
		return out, e
	}
	if out.EntityRevision != selection.EntityRevision || out.TakeRevision != selection.TakeRevision {
		return out, domain.E("reference_video_source_changed", "所选对象或Take版本已变化")
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
