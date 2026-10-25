package data

import (
	"context"
	"orafo/internal/domain"
)

// CheckVideoEnhancementWrite rechecks the current membership, rather than
// trusting a role captured when a long local media operation was prepared.
func (s *Store) CheckVideoEnhancementWrite(ctx context.Context, p Principal, project string) error {
	if !CanEdit(p) {
		return domain.E("forbidden", "视频处理需要当前工作室的编辑权限")
	}
	var allowed bool
	err := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM projects p JOIN memberships m ON m.workspace_id=p.workspace_id WHERE p.id=$1 AND p.workspace_id=$2 AND p.status<>'archived' AND p.paused_at IS NULL AND m.user_id=$3 AND m.disabled_at IS NULL AND m.role IN ('owner','editor'))`, project, p.WorkspaceID, p.UserID).Scan(&allowed)
	if err != nil {
		return err
	}
	if !allowed {
		return domain.E("forbidden", "项目已归档或视频处理权限已撤回")
	}
	return nil
}
