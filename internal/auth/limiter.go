package auth

import (
	"sync"
	"time"
)

// Limiter is a token bucket per key: a burst of limit attempts, refilled at
// one attempt every window/limit.
//
// It is kept in GCRA form (the Generic Cell Rate Algorithm, ITU-T I.371): per
// key only the time at which the bucket will be full again, which keeps the
// arithmetic exact in durations instead of fractional tokens.
type Limiter struct {
	interval time.Duration // refill time of one attempt
	burst    time.Duration // how far ahead of now the full time may run
	window   time.Duration

	mu    sync.Mutex
	full  map[string]time.Time
	swept time.Time
}

func NewLimiter(limit int, window time.Duration) *Limiter {
	interval := window / time.Duration(limit)
	return &Limiter{interval: interval, burst: window - interval, window: window, full: map[string]time.Time{}}
}

// Allow reports whether an attempt for key at now is within the limit, and if
// so counts it. Denied attempts are not counted.
func (l *Limiter) Allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sweep(now)
	full := l.full[key]
	if full.Before(now) {
		full = now
	}
	if full.Sub(now) > l.burst {
		return false
	}
	l.full[key] = full.Add(l.interval)
	return true
}

// sweep forgets, at most once a window, the keys whose bucket is full by now:
// they decide exactly like a key never seen. The map thus holds only keys
// with an attempt in the last two windows.
func (l *Limiter) sweep(now time.Time) {
	if now.Sub(l.swept) < l.window {
		return
	}
	for key, full := range l.full {
		if !full.After(now) {
			delete(l.full, key)
		}
	}
	l.swept = now
}

// Len returns how many keys the limiter holds.
func (l *Limiter) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.full)
}
