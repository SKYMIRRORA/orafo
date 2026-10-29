package harness

import (
	"context"
	"log/slog"
	"time"
)

// MeterDriftLoop is a read-only reconciliation observer. It periodically
// reports billing holds whose attempt reached a terminal state while the hold
// stayed 'held' (the finish step never landed). It never settles, releases or
// mutates any ledger row; flagged operations stay held for human/CLI review.
func (a *Activities) MeterDriftLoop(ctx context.Context) {
	ticker := time.NewTicker(10 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		scanCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		rows, err := a.Repo.MeterDriftReport(scanCtx, 5*time.Minute, 100)
		cancel()
		if err != nil {
			if ctx.Err() == nil {
				slog.Error("meter drift scan failed", "error", err)
			}
			continue
		}
		if len(rows) == 0 {
			continue
		}
		slog.Warn("meter drift observed: held operations with terminal attempts", "count", len(rows))
		for _, row := range rows {
			slog.Warn("meter drift operation", "operation", row.OperationID, "run", row.RunID, "attemptState", row.AttemptState, "credits", row.Credits, "holdAgeSeconds", row.HoldAgeSeconds)
		}
	}
}
