package data

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// CheckProjectTx has CheckProject's read authorization/error semantics. Locks
// are project -> current membership, before a caller's Run/source row locks.
// It never borrows the pool and does not grant generation or edit permission.
func CheckProjectTx(ctx context.Context, tx pgx.Tx, p Principal, id string) error {
	var found string
	err := tx.QueryRow(ctx, `SELECT id::text FROM projects WHERE id=$1 AND workspace_id=$2 FOR SHARE`, id, p.WorkspaceID).Scan(&found)
	if err == nil {
		err = tx.QueryRow(ctx, `SELECT user_id::text FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, p.WorkspaceID, p.UserID).Scan(&found)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.E("not_found", "项目不存在或无权访问")
	}
	return err
}

// ResolveBriefInputsAuthorizedTx is the standard production loader bridge.
// Snapshot-only ResolveBriefInputsTx is not, by itself, an authorization check.
func ResolveBriefInputsAuthorizedTx(ctx context.Context, tx pgx.Tx, p Principal, project, branch string, targets []string) (domain.BriefInputSnapshot, error) {
	if err := CheckProjectTx(ctx, tx, p, project); err != nil {
		return domain.BriefInputSnapshot{}, err
	}
	return ResolveBriefInputsTx(ctx, tx, project, branch, targets)
}
