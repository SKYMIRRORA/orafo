package harness

import "sync"

// runEventBroker wakes SSE subscribers when durable runtime events are written.
// Notifications are best-effort and may coalesce; readers always re-query by seq.
type runEventBroker struct {
	mu   sync.Mutex
	subs map[string]map[chan struct{}]struct{}
}

func newRunEventBroker() *runEventBroker {
	return &runEventBroker{subs: map[string]map[chan struct{}]struct{}{}}
}

// Subscribe registers for wakeups on one runID. The channel is closed on cancel.
func (b *runEventBroker) Subscribe(runID string) (<-chan struct{}, func()) {
	if b == nil || runID == "" {
		ch := make(chan struct{})
		close(ch)
		return ch, func() {}
	}
	ch := make(chan struct{}, 1)
	b.mu.Lock()
	if b.subs[runID] == nil {
		b.subs[runID] = map[chan struct{}]struct{}{}
	}
	b.subs[runID][ch] = struct{}{}
	b.mu.Unlock()
	var once sync.Once
	cancel := func() {
		once.Do(func() {
			b.mu.Lock()
			if set := b.subs[runID]; set != nil {
				delete(set, ch)
				if len(set) == 0 {
					delete(b.subs, runID)
				}
			}
			b.mu.Unlock()
			close(ch)
		})
	}
	return ch, cancel
}

// Notify wakes all current subscribers for runID without blocking writers.
func (b *runEventBroker) Notify(runID string) {
	if b == nil || runID == "" {
		return
	}
	b.mu.Lock()
	set := b.subs[runID]
	chans := make([]chan struct{}, 0, len(set))
	for ch := range set {
		chans = append(chans, ch)
	}
	b.mu.Unlock()
	for _, ch := range chans {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (b *runEventBroker) subscriberCount(runID string) int {
	if b == nil {
		return 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.subs[runID])
}
