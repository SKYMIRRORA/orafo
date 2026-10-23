package main

import (
	"context"
	"testing"
	"time"
)

func TestBackgroundJobStartup(t *testing.T) {
	for _, setting := range []string{"true", "", "false", "TRUE", "1", " true "} {
		t.Run("disabled="+setting, func(t *testing.T) {
			t.Setenv("ORAFO_BACKGROUND_JOBS_DISABLED", setting)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			called := make(chan context.Context, 1)
			started := startBackgroundJob(ctx, func(received context.Context) { called <- received })
			if setting == "true" {
				if started {
					t.Fatal("operator-disabled background work was started")
				}
				select {
				case <-called:
					t.Fatal("disabled background callback ran")
				default:
				}
				return
			}
			if !started {
				t.Fatal("normal startup unexpectedly suppressed background work")
			}
			select {
			case received := <-called:
				if received != ctx {
					t.Fatal("background work did not receive the API lifetime context")
				}
			case <-time.After(time.Second):
				t.Fatal("enabled background callback never ran")
			}
		})
	}
}
