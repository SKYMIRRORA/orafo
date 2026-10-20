package harness

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ResolveBranch freezes the selected branch at admission; the project's default
// pointer is never consulted again during execution or candidate registration.
func (r *Repository) ResolveBranch(ctx context.Context, workspace, project, branch string) (string, error) {
	if branch == "" {
		if err := r.Pool.QueryRow(ctx, `SELECT branch_id FROM projects WHERE id::text=$1 AND workspace_id::text=$2`, project, workspace).Scan(&branch); err != nil {
			return "", err
		}
	}
	if _, err := uuid.Parse(branch); err != nil {
		return "", &RuntimeError{"BRANCH_INVALID", "Branch id must be a UUID"}
	}
	var found string
	err := r.Pool.QueryRow(ctx, `SELECT id FROM branches WHERE id::text=$1 AND project_id::text=$2 AND workspace_id::text=$3`, branch, project, workspace).Scan(&found)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", &RuntimeError{"BRANCH_UNAVAILABLE", "Branch is not part of the authorized project"}
	}
	return found, err
}

type branchQuery interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func validateBranch(ctx context.Context, query branchQuery, scope Scope, lock bool) error {
	// Historical production runs are backfilled by 009_runtime_branch.sql. The
	// empty case remains for pre-branch repository fixtures and internal callers.
	if scope.BranchID == "" {
		return nil
	}
	suffix := ""
	if lock {
		suffix = " FOR SHARE"
	}
	var found string
	err := query.QueryRow(ctx, `SELECT id FROM branches WHERE id::text=$1 AND project_id::text=$2 AND workspace_id::text=$3`+suffix, scope.BranchID, scope.ProjectID, scope.WorkspaceID).Scan(&found)
	if errors.Is(err, pgx.ErrNoRows) {
		return &RuntimeError{"BRANCH_UNAVAILABLE", "Frozen branch is no longer available"}
	}
	if err != nil {
		return err
	}
	for _, id := range scope.ObjectIDs {
		err = query.QueryRow(ctx, `SELECT id FROM creative_entities WHERE id::text=$1 AND branch_id::text=$2 AND project_id::text=$3 AND workspace_id::text=$4`+suffix, id, scope.BranchID, scope.ProjectID, scope.WorkspaceID).Scan(&found)
		if errors.Is(err, pgx.ErrNoRows) {
			return &RuntimeError{"TARGET_BRANCH_MISMATCH", "Target object is outside the frozen branch"}
		}
		if err != nil {
			return err
		}
	}
	return nil
}
