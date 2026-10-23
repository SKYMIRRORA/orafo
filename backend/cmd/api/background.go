package main

import (
	"context"
	"os"
)

// This process-only operator switch leaves stored schedules and HTTP handlers
// intact while allowing permission checks without starting autonomous work.
func startBackgroundJob(ctx context.Context, run func(context.Context)) bool {
	if os.Getenv("ORAFO_BACKGROUND_JOBS_DISABLED") == "true" {
		return false
	}
	go run(ctx)
	return true
}
