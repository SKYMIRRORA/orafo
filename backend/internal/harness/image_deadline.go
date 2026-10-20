package harness

import (
	"context"
	"time"
)

// The image activity has headroom to durably settle a slow synchronous request.
// Its larger infrastructure limit must never renew the original user budget.
func imageRunContext(ctx context.Context, run Run) (context.Context, context.CancelFunc) {
	if run.Modality != "image" {
		return ctx, func() {}
	}
	return context.WithDeadline(ctx, run.CreatedAt.Add(time.Duration(run.Budget.MaxDurationSeconds)*time.Second))
}
