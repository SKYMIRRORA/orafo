package harness

import (
	"context"
	"time"
)

// MeterDriftRow is one billing hold whose attempt reached a terminal state but
// the hold is still 'held': the finish step never landed. The report is strictly
// read-only; it never settles, releases or mutates any ledger row.
type MeterDriftRow struct {
	OperationID    string  `json:"operationId"`
	RunID          string  `json:"runId"`
	AttemptState   string  `json:"attemptState"`
	Credits        int64   `json:"credits"`
	HoldAgeSeconds float64 `json:"holdAgeSeconds"`
}

// MeterDriftReport lists held operations whose attempt is terminal
// (succeeded/failed/cancelled). Attempts in unknown_outcome or accepted_pending
// legitimately stay held pending reconciliation and are excluded.
func (r *Repository) MeterDriftReport(ctx context.Context, minAge time.Duration, limit int) ([]MeterDriftRow, error) {
	rows, e := r.Pool.Query(ctx, `SELECT h.operation_id, a.run_id, a.status, h.reserved_credits, EXTRACT(EPOCH FROM (now()-h.created_at)) FROM billing_holds h JOIN runtime_attempts a ON a.operation_id=h.operation_id WHERE h.status='held' AND a.status IN ('succeeded','failed','cancelled') AND h.created_at < now()-$1::interval ORDER BY h.created_at ASC LIMIT $2`, minAge.String(), limit)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []MeterDriftRow{}
	for rows.Next() {
		var v MeterDriftRow
		if e = rows.Scan(&v.OperationID, &v.RunID, &v.AttemptState, &v.Credits, &v.HoldAgeSeconds); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
