package objectstore

import (
	"context"
	"sync"
	"time"
)

// Cooperates with existing holders of this exact mutex without an uncancellable
// Lock call or a goroutine that could acquire the lock after its caller returned.
func lockContext(ctx context.Context, mu *sync.Mutex) error {
	acquire := func() (bool, error) {
		if e := ctx.Err(); e != nil {
			return false, e
		}
		if !mu.TryLock() {
			return false, nil
		}
		if e := ctx.Err(); e != nil {
			mu.Unlock()
			return false, e
		}
		return true, nil
	}
	if acquired, e := acquire(); acquired || e != nil {
		return e
	}
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if acquired, e := acquire(); acquired || e != nil {
				return e
			}
		}
	}
}
