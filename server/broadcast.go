package server

import (
	"sync"

	"github.com/Autumn-27/artex/db"
)

// Broadcaster is a per-task in-process pub/sub for live activity events. The
// engine publishes each appended activity at its single emit point; SSE handlers
// subscribe per task. Storage (activity table) and the live stream come from the
// same Publish call, so they never diverge.
type Broadcaster struct {
	mu   sync.Mutex
	subs map[string]map[chan db.Activity]struct{} // task id -> set of subscriber channels
}

func NewBroadcaster() *Broadcaster {
	return &Broadcaster{subs: map[string]map[chan db.Activity]struct{}{}}
}

// Subscribe returns a buffered channel of activities for a task plus an
// unsubscribe func the caller must invoke (defer) to release it.
func (b *Broadcaster) Subscribe(task string) (<-chan db.Activity, func()) {
	ch := make(chan db.Activity, 256)
	b.mu.Lock()
	if b.subs[task] == nil {
		b.subs[task] = map[chan db.Activity]struct{}{}
	}
	b.subs[task][ch] = struct{}{}
	b.mu.Unlock()

	var once sync.Once
	return ch, func() {
		once.Do(func() {
			b.mu.Lock()
			closed := false
			if m := b.subs[task]; m != nil {
				if _, ok := m[ch]; ok {
					delete(m, ch)
					closed = true
					if len(m) == 0 {
						delete(b.subs, task)
					}
				}
			}
			b.mu.Unlock()
			// An overflow already removed and closed this channel; closing it
			// again would panic. Unsubscribe stays idempotent with the consumer.
			if closed {
				close(ch)
			}
		})
	}
}

// Publish fans an activity out to all subscribers of a task. Non-blocking: a
// subscriber whose buffer is full is disconnected after its ordered buffered
// prefix instead of silently skipping an ID. The SSE client reconnects with its
// last seq cursor and replays the gap from the database, so the stream never
// stalls the engine and never lies about the ordering.
func (b *Broadcaster) Publish(task string, a db.Activity) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var overflow []chan db.Activity
	for ch := range b.subs[task] {
		select {
		case ch <- a:
		default:
			overflow = append(overflow, ch)
		}
	}
	for _, ch := range overflow {
		delete(b.subs[task], ch)
		close(ch)
	}
	if m := b.subs[task]; m != nil && len(m) == 0 {
		delete(b.subs, task)
	}
}
