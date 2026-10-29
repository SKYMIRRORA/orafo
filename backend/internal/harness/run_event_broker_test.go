package harness

import (
	"testing"
	"time"
)

func TestRunEventBrokerNotifyWakesSubscriber(t *testing.T) {
	b := newRunEventBroker()
	ch, cancel := b.Subscribe("run-a")
	defer cancel()
	b.Notify("run-a")
	select {
	case <-ch:
	case <-time.After(time.Second):
		t.Fatal("expected wakeup")
	}
}

func TestRunEventBrokerNotifyCoalesces(t *testing.T) {
	b := newRunEventBroker()
	ch, cancel := b.Subscribe("run-a")
	defer cancel()
	b.Notify("run-a")
	b.Notify("run-a")
	b.Notify("run-a")
	select {
	case <-ch:
	case <-time.After(time.Second):
		t.Fatal("expected wakeup")
	}
	select {
	case <-ch:
		t.Fatal("extra wakeup should coalesce on buffer of 1")
	default:
	}
}

func TestRunEventBrokerCancelStopsDelivery(t *testing.T) {
	b := newRunEventBroker()
	ch, cancel := b.Subscribe("run-a")
	cancel()
	if b.subscriberCount("run-a") != 0 {
		t.Fatalf("subscribers=%d", b.subscriberCount("run-a"))
	}
	select {
	case _, ok := <-ch:
		if ok {
			t.Fatal("channel should be closed")
		}
	default:
		t.Fatal("closed channel should be readable")
	}
	b.Notify("run-a") // must not panic
}

func TestRunEventBrokerIgnoresOtherRuns(t *testing.T) {
	b := newRunEventBroker()
	ch, cancel := b.Subscribe("run-a")
	defer cancel()
	b.Notify("run-b")
	select {
	case <-ch:
		t.Fatal("woke wrong run")
	default:
	}
}
