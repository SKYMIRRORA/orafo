package harness

import (
	"testing"
	"time"
)

func TestRepositoryNotifyRunEventsWakesSubscriber(t *testing.T) {
	repo := &Repository{runEvents: newRunEventBroker()}
	ch, cancel := repo.SubscribeRunEvents("run-wake")
	defer cancel()
	started := time.Now()
	go func() {
		time.Sleep(20 * time.Millisecond)
		repo.NotifyRunEvents("run-wake")
	}()
	select {
	case <-ch:
		if time.Since(started) > time.Second {
			t.Fatal("wakeup too slow for writer-side notify")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("expected writer-side wakeup")
	}
}
