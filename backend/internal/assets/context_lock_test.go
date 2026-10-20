package assets

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestCacheLockDeadlineDoesNotWaitForExistingHolder(t *testing.T) {
	var mu sync.Mutex
	mu.Lock() // Existing archive/registration code uses this same mutex directly.
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	completed := make(chan error, 1)
	go func() { completed <- lockCacheContext(ctx, &mu) }()
	select {
	case e := <-completed:
		if !errors.Is(e, context.DeadlineExceeded) {
			t.Fatalf("deadline did not propagate: %v", e)
		}
	case <-time.After(2 * time.Second):
		mu.Unlock()
		t.Fatal("cancelled waiter remained blocked on the existing holder")
	}
	if mu.TryLock() {
		mu.Unlock()
		t.Fatal("waiter released a lock it did not own")
	}
	mu.Unlock()
	if !mu.TryLock() {
		t.Fatal("cancelled waiter acquired the lock after returning")
	}
	mu.Unlock()
}

func TestCacheLockAcquiresAfterLegacyUnlock(t *testing.T) {
	var mu sync.Mutex
	mu.Lock()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	completed := make(chan error, 1)
	go func() { completed <- lockCacheContext(ctx, &mu) }()
	select {
	case e := <-completed:
		mu.Unlock()
		t.Fatalf("acquired while legacy holder still owned mutex: %v", e)
	case <-time.After(20 * time.Millisecond):
	}
	mu.Unlock()
	if e := <-completed; e != nil {
		t.Fatal(e)
	}
	if mu.TryLock() {
		mu.Unlock()
		t.Fatal("successful acquire did not hold the shared mutex")
	}
	mu.Unlock()
}

func TestCacheLockRejectsAlreadyCancelledContext(t *testing.T) {
	var mu sync.Mutex
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if e := lockCacheContext(ctx, &mu); !errors.Is(e, context.Canceled) {
		t.Fatalf("cancelled uncontended acquire succeeded: %v", e)
	}
	if !mu.TryLock() {
		t.Fatal("cancelled acquire left the mutex held")
	}
	mu.Unlock()
}
