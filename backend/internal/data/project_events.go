package data

import (
	"context"

	"github.com/google/uuid"
	"orafo/internal/domain"
)

// ProjectEvent is one public project history row. Hand-written SQL in this
// package is the source of truth; the quarantined sqlc stub is not.
type ProjectEvent struct {
	Seq     int64
	Payload []byte
}

// Events returns public project history after cursor, newest-bounded.
func (s *Store) Events(ctx context.Context, projectID string, cursor int64) ([]ProjectEvent, error) {
	id, e := uuid.Parse(projectID)
	if e != nil {
		return nil, domain.E("invalid_argument", "项目 ID 必须为 UUID")
	}
	const q = `SELECT e.seq, (e.payload || jsonb_build_object('branchId',c.branch_id))::jsonb AS payload
FROM domain_events e JOIN commands c ON c.id=e.command_id
WHERE e.project_id = $1 AND e.seq > $2 ORDER BY e.seq LIMIT 100`
	rows, err := s.Pool.Query(ctx, q, id, cursor)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ProjectEvent
	for rows.Next() {
		var item ProjectEvent
		if err := rows.Scan(&item.Seq, &item.Payload); err != nil {
			return nil, err
		}
		item.Payload, err = publicProjectEventPayload(item.Payload)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
