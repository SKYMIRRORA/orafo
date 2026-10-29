package main

import (
	"context"
	"errors"
	"testing"
)

type heartbeatFixture struct {
	ids    []string
	states []string
	queues [][]string
	fail   bool
}

func (f *heartbeatFixture) RecordConsoleWorkerHeartbeat(_ context.Context, id, state string, queues []string) error {
	f.ids = append(f.ids, id)
	f.states = append(f.states, state)
	f.queues = append(f.queues, append([]string{}, queues...))
	if f.fail {
		return errors.New("fixture unavailable")
	}
	return nil
}
func TestConsoleObservationsWorkerKeepsOriginalBootAndDoesNotClaimStoppedBeforeShutdown(t *testing.T) {
	f := &heartbeatFixture{}
	queues := []string{"orafo-creative"}
	o := newWorkerObservation(f, queues)
	queues[0] = "changed"
	ctx, cancel := context.WithCancel(context.Background())
	finish := o.ready(ctx)
	cancel()
	finish()
	if len(f.states) != 2 || f.states[0] != "starting" || f.states[1] != "ready" || f.ids[0] != f.ids[1] || f.queues[1][0] != "orafo-creative" {
		t.Fatal(f)
	}
	// main records stopped only after its registered Temporal Stop defers return.
	o.record("stopped")
	if f.states[2] != "stopped" || f.ids[2] != f.ids[0] {
		t.Fatal(f)
	}
}
func TestConsoleObservationsHeartbeatFailureDoesNotAbortWorkOrInventSuccess(t *testing.T) {
	f := &heartbeatFixture{fail: true}
	o := newWorkerObservation(f, []string{"orafo-creative"})
	finish := o.ready(context.Background())
	finish()
	o.record("startup_failed")
	if len(f.states) != 3 || f.states[2] != "startup_failed" {
		t.Fatal(f)
	}
}
