package objectstore

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestEnsureDeadlineDoesNotWaitForOtherAssetInitialization(t *testing.T) {
	store := &S3{ready: true}
	store.mu.Lock()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	completed := make(chan error, 1)
	go func() { completed <- store.Ensure(ctx) }()
	select {
	case e := <-completed:
		if !errors.Is(e, context.DeadlineExceeded) {
			t.Fatalf("Ensure lost deadline: %v", e)
		}
	case <-time.After(2 * time.Second):
		store.mu.Unlock()
		t.Fatal("Ensure was blocked by an unrelated asset after deadline")
	}
	if store.mu.TryLock() {
		store.mu.Unlock()
		t.Fatal("Ensure released another request's lock")
	}
	store.mu.Unlock()
	if !store.mu.TryLock() {
		t.Fatal("cancelled Ensure later acquired the mutex")
	}
	store.mu.Unlock()
}

func TestEnsureAcquiresAfterHolderReleases(t *testing.T) {
	store := &S3{ready: true}
	store.mu.Lock()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	completed := make(chan error, 1)
	go func() { completed <- store.Ensure(ctx) }()
	select {
	case e := <-completed:
		store.mu.Unlock()
		t.Fatalf("Ensure bypassed mutex: %v", e)
	case <-time.After(20 * time.Millisecond):
	}
	store.mu.Unlock()
	if e := <-completed; e != nil {
		t.Fatal(e)
	}
	if !store.mu.TryLock() {
		t.Fatal("successful Ensure retained initialization mutex")
	}
	store.mu.Unlock()
}

func TestEnsureCancelledContextDoesNotUseReadyShortcut(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	store := &S3{ready: true}
	if e := store.Ensure(ctx); !errors.Is(e, context.Canceled) {
		t.Fatalf("ready shortcut ignored cancellation: %v", e)
	}
	if !store.mu.TryLock() {
		t.Fatal("cancelled Ensure held mutex")
	}
	store.mu.Unlock()
}
