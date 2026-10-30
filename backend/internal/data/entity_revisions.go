package data

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// EntityRevisionView is one immutable entity_revisions row for revisit.
// Snapshot is the original after-image JSON (may be JSON null for deletes).
type EntityRevisionView struct {
	ResourceID   string          `json:"resourceId"`
	ResourceType string          `json:"resourceType"`
	Revision     int64           `json:"revision"`
	CommandID    string          `json:"commandId"`
	CreatedAt    time.Time       `json:"createdAt"`
	BranchID     string          `json:"branchId,omitempty"`
	Snapshot     json.RawMessage `json:"snapshot"`
}

// EntityRevisionMeta lists revision identity without snapshot bodies.
type EntityRevisionMeta struct {
	Revision     int64     `json:"revision"`
	CommandID    string    `json:"commandId"`
	CreatedAt    time.Time `json:"createdAt"`
	HasSnapshot  bool      `json:"hasSnapshot"`
	ResourceType string    `json:"resourceType"`
}

func (s *Store) checkProjectBranch(ctx context.Context, p Principal, project, branch string) error {
	if e := s.CheckProject(ctx, p, project); e != nil {
		return e
	}
	if !domain.ValidID(branch) {
		return domain.E("invalid_argument", "方案ID无效")
	}
	var ok bool
	if e := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM branches WHERE id=$1 AND project_id=$2)`, branch, project).Scan(&ok); e != nil {
		return e
	}
	if !ok {
		return domain.E("not_found", "方案不存在或不属于本项目")
	}
	return nil
}

func snapshotBranchID(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var row domain.Row
	if json.Unmarshal(raw, &row) != nil {
		return ""
	}
	if v := domain.String(row, "branch_id"); v != "" {
		return v
	}
	return domain.String(row, "branchId")
}

// EntityRevision returns one immutable creative-entity revision (read-only).
func (s *Store) EntityRevision(ctx context.Context, p Principal, project, branch, entityID string, revision int64) (EntityRevisionView, error) {
	var out EntityRevisionView
	if e := s.checkProjectBranch(ctx, p, project, branch); e != nil {
		return out, e
	}
	if !domain.ValidID(entityID) {
		return out, domain.E("invalid_argument", "实体ID无效")
	}
	if revision < 1 {
		return out, domain.E("invalid_argument", "修订号无效")
	}
	var snap []byte
	e := s.Pool.QueryRow(ctx, `
SELECT resource_id::text, resource_type, revision, command_id::text, created_at, snapshot
FROM entity_revisions
WHERE project_id=$1 AND resource_id=$2 AND revision=$3 AND resource_type='entity'
ORDER BY created_at ASC
LIMIT 1`, project, entityID, revision).Scan(
		&out.ResourceID, &out.ResourceType, &out.Revision, &out.CommandID, &out.CreatedAt, &snap,
	)
	if e != nil {
		if errors.Is(e, pgx.ErrNoRows) {
			return out, domain.E("not_found", "此实体历史修订不可用")
		}
		return out, e
	}
	if len(snap) == 0 {
		snap = []byte("null")
	}
	out.Snapshot = json.RawMessage(append([]byte(nil), snap...))

	var liveBranch string
	liveErr := s.Pool.QueryRow(ctx, `SELECT branch_id::text FROM creative_entities WHERE id=$1 AND project_id=$2`, entityID, project).Scan(&liveBranch)
	snapBranch := snapshotBranchID(out.Snapshot)
	switch {
	case liveErr == nil && liveBranch == branch:
		out.BranchID = branch
	case liveErr == nil && liveBranch != branch:
		return EntityRevisionView{}, domain.E("not_found", "此实体历史修订不在当前方案")
	case errors.Is(liveErr, pgx.ErrNoRows) && (snapBranch == branch || snapBranch == ""):
		out.BranchID = branch
	default:
		if liveErr != nil && !errors.Is(liveErr, pgx.ErrNoRows) {
			return EntityRevisionView{}, liveErr
		}
		return EntityRevisionView{}, domain.E("not_found", "此实体历史修订不在当前方案")
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return EntityRevisionView{}, e
	}
	return out, nil
}

// ListEntityRevisions returns newest-first revision metadata (read-only, no bodies).
func (s *Store) ListEntityRevisions(ctx context.Context, p Principal, project, branch, entityID string) ([]EntityRevisionMeta, error) {
	if e := s.checkProjectBranch(ctx, p, project, branch); e != nil {
		return nil, e
	}
	if !domain.ValidID(entityID) {
		return nil, domain.E("invalid_argument", "实体ID无效")
	}
	var liveBranch string
	liveErr := s.Pool.QueryRow(ctx, `SELECT branch_id::text FROM creative_entities WHERE id=$1 AND project_id=$2`, entityID, project).Scan(&liveBranch)
	if liveErr == nil && liveBranch != branch {
		return nil, domain.E("not_found", "实体不在当前方案")
	}
	if liveErr != nil && !errors.Is(liveErr, pgx.ErrNoRows) {
		return nil, liveErr
	}
	rows, e := s.Pool.Query(ctx, `
SELECT revision, command_id::text, created_at, resource_type,
       snapshot IS NOT NULL AND snapshot::text <> 'null' AS has_snapshot,
       COALESCE(snapshot->>'branch_id', snapshot->>'branchId', '') AS snap_branch
FROM entity_revisions
WHERE project_id=$1 AND resource_id=$2 AND resource_type='entity'
ORDER BY revision DESC, created_at DESC`, project, entityID)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []EntityRevisionMeta{}
	for rows.Next() {
		var m EntityRevisionMeta
		var snapBranch string
		if e = rows.Scan(&m.Revision, &m.CommandID, &m.CreatedAt, &m.ResourceType, &m.HasSnapshot, &snapBranch); e != nil {
			return nil, e
		}
		if liveErr == nil || snapBranch == branch || snapBranch == "" {
			out = append(out, m)
		}
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	return out, nil
}
