package main

import (
	"context"
	"log"
	"orafo/internal/domain"
	"time"
)

type consoleHeartbeatWriter interface {
	RecordConsoleWorkerHeartbeat(context.Context, string, string, []string) error
}
type workerObservation struct {
	writer   consoleHeartbeatWriter
	instance string
	queues   []string
}

func newWorkerObservation(writer consoleHeartbeatWriter, queues []string) *workerObservation {
	o := &workerObservation{writer: writer, instance: domain.ID(), queues: append([]string{}, queues...)}
	o.record("starting")
	log.Printf("worker observation instance=%s", o.instance)
	return o
}
func (o *workerObservation) record(state string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := o.writer.RecordConsoleWorkerHeartbeat(ctx, o.instance, state, o.queues); err != nil {
		log.Print("worker observation unavailable; no fresh observation was recorded")
	}
}

// Called only after every configured Temporal worker has successfully started.
func (o *workerObservation) ready(ctx context.Context) func() {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	o.record("ready")
	go func() {
		defer close(done)
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				o.record("ready")
			}
		}
	}()
	return func() { cancel(); <-done }
}
func (o *workerObservation) startupFailed(message string) {
	o.record("startup_failed")
	log.Fatal(message)
}
