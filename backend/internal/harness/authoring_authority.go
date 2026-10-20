package harness

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// Authoring and project.archive serialize on the same project row. Always lock
// the project, then the membership, before touching method or memory rows.
// These locks live through the caller's write and commit; a preflight check
// alone would allow a concurrent archive or role change to win between checks.
func projectAuthoringAuthority(ctx context.Context, tx pgx.Tx, scope Scope) error {
	var status string
	if e := tx.QueryRow(ctx, `SELECT status FROM projects WHERE id::text=$1 AND workspace_id::text=$2 FOR SHARE`, scope.ProjectID, scope.WorkspaceID).Scan(&status); e != nil {
		return e
	}
	if status != "active" {
		return &RuntimeError{"PROJECT_ARCHIVED", "项目已归档，请恢复项目后再编辑方法、提示词或记忆"}
	}
	var role string
	e := tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id::text=$1 AND user_id::text=$2 AND disabled_at IS NULL FOR SHARE`, scope.WorkspaceID, scope.ActorID).Scan(&role)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	if e != nil || role != "owner" && role != "editor" {
		return &RuntimeError{"AUTH_REVOKED", "当前身份不能编辑方法、提示词或记忆"}
	}
	return nil
}
