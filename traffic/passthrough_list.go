package traffic

import (
	"sync"
	"time"
)

const (
	// passTTL bounds how long a host stays in transparent passthrough after a
	// proxy-caused MITM failure. When it lapses the host is retried with MITM +
	// recording, so a one-off hiccup does not blind the recorder permanently.
	passTTL = 30 * time.Minute
	// passMax caps the passthrough set; at the cap the oldest entry is evicted
	// (and therefore retried) so a flood of failing hosts cannot grow it forever.
	passMax = 256
)

// passList is the set of hosts currently tunneled transparently (Traffic.pass),
// with TTL expiry and a size cap. The zero value is ready to use.
type passList struct {
	mu  sync.Mutex
	m   map[string]time.Time // host -> when it was flagged
	now func() time.Time     // test hook; nil → time.Now
}

func (l *passList) time() time.Time {
	if l.now != nil {
		return l.now()
	}
	return time.Now()
}

// flag marks host for passthrough. already is true when the host was flagged
// before and its TTL has not lapsed (so callers log only on the transition).
func (l *passList) flag(host string) (already bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.time()
	if l.m == nil {
		l.m = map[string]time.Time{}
	}
	if t, ok := l.m[host]; ok && now.Sub(t) < passTTL {
		return true
	}
	if _, ok := l.m[host]; !ok && len(l.m) >= passMax {
		l.evictOldestLocked()
	}
	l.m[host] = now
	return false
}

// tunneled reports whether host is currently in the passthrough set. An expired
// entry is dropped on lookup, so the host returns to MITM + recording once its
// TTL lapses.
func (l *passList) tunneled(host string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	t, ok := l.m[host]
	if !ok {
		return false
	}
	if l.time().Sub(t) >= passTTL {
		delete(l.m, host)
		return false
	}
	return true
}

// evictOldestLocked drops the stalest entry; the evicted host is retried with
// MITM on its next connection, which is the desired behavior under pressure.
func (l *passList) evictOldestLocked() {
	var oldest string
	var oldestT time.Time
	first := true
	for h, t := range l.m {
		if first || t.Before(oldestT) {
			oldest, oldestT, first = h, t, false
		}
	}
	if !first {
		delete(l.m, oldest)
	}
}
