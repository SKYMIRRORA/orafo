package harness

import (
	"context"
	"time"
)

const runtimeEventNotifyChannel = "orafo_runtime_events"

// EnsureRunEventListener starts a dedicated LISTEN loop once per repository.
// Safe to call from many SSE connections.
func (r *Repository) EnsureRunEventListener() {
	if r == nil || r.Pool == nil {
		return
	}
	r.runEventOnce.Do(func() {
		if r.runEvents == nil {
			r.runEvents = newRunEventBroker()
		}
		go r.listenRuntimeEvents()
	})
}

func (r *Repository) eventBroker() *runEventBroker {
	if r == nil {
		return newRunEventBroker()
	}
	if r.runEvents == nil {
		// Prefer NewRepository; fall back for ad-hoc test repositories.
		r.runEvents = newRunEventBroker()
	}
	return r.runEvents
}

func (r *Repository) SubscribeRunEvents(runID string) (<-chan struct{}, func()) {
	if r == nil {
		ch := make(chan struct{})
		close(ch)
		return ch, func() {}
	}
	r.EnsureRunEventListener()
	return r.eventBroker().Subscribe(runID)
}

func (r *Repository) NotifyRunEvents(runID string) {
	if r == nil {
		return
	}
	r.eventBroker().Notify(runID)
}

func (r *Repository) listenRuntimeEvents() {
	backoff := time.Second
	for {
		err := r.listenRuntimeEventsOnce()
		if err == nil {
			backoff = time.Second
			continue
		}
		time.Sleep(backoff)
		if backoff < 8*time.Second {
			backoff *= 2
		}
	}
}

func (r *Repository) listenRuntimeEventsOnce() error {
	ctx := context.Background()
	conn, err := r.Pool.Acquire(ctx)
	if err != nil {
		return err
	}
	// Hold the connection for the lifetime of LISTEN; release only on exit.
	defer conn.Release()
	if _, err = conn.Exec(ctx, "LISTEN "+runtimeEventNotifyChannel); err != nil {
		return err
	}
	for {
		n, err := conn.Conn().WaitForNotification(ctx)
		if err != nil {
			return err
		}
		if n != nil && n.Payload != "" {
			r.NotifyRunEvents(n.Payload)
		}
	}
}
