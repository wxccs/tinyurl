package ratelimit

import (
	"sync"
	"time"
)

type entry struct {
	start time.Time
	count int
}

// Limiter is an in-memory fixed-window rate limiter keyed by caller-provided
// keys (typically scope + client IP). State is per process.
type Limiter struct {
	window    time.Duration
	now       func() time.Time
	mu        sync.Mutex
	entries   map[string]*entry
	lastSweep time.Time
}

func New(window time.Duration) *Limiter {
	return newLimiter(window, time.Now)
}

func newLimiter(window time.Duration, now func() time.Time) *Limiter {
	if window <= 0 {
		window = time.Minute
	}
	return &Limiter{
		window:  window,
		now:     now,
		entries: make(map[string]*entry),
	}
}

// Allow records a request for key and reports whether it is within limit.
// When rejected, retryAfter is the remaining time in the current window.
// A limit <= 0 disables limiting for the call.
func (l *Limiter) Allow(key string, limit int) (bool, time.Duration) {
	if limit <= 0 {
		return true, 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	l.sweepLocked(now)

	e, ok := l.entries[key]
	if !ok || now.Sub(e.start) >= l.window {
		l.entries[key] = &entry{start: now, count: 1}
		return true, 0
	}
	if e.count >= limit {
		retry := l.window - now.Sub(e.start)
		if retry < 0 {
			retry = 0
		}
		return false, retry
	}
	e.count++
	return true, 0
}

func (l *Limiter) sweepLocked(now time.Time) {
	if now.Sub(l.lastSweep) < l.window && !l.lastSweep.IsZero() {
		return
	}
	for key, e := range l.entries {
		if now.Sub(e.start) >= l.window {
			delete(l.entries, key)
		}
	}
	l.lastSweep = now
}
