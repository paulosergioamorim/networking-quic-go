package auth_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/auth"
)

// 3 attempts a minute: a burst of 3, then one more every 20 seconds.
const (
	limit  = 3
	window = time.Minute
)

var t0 = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

// allowed counts how many of n attempts for key at now the limiter admits.
func allowed(l *auth.Limiter, key string, now time.Time, n int) int {
	count := 0
	for range n {
		if l.Allow(key, now) {
			count++
		}
	}
	return count
}

func TestLimiter(t *testing.T) {
	tests := []struct {
		name  string
		steps func(l *auth.Limiter) []int // admitted counts, compared with want
		want  []int
	}{
		{"burst up to the limit, then denied", func(l *auth.Limiter) []int {
			return []int{allowed(l, "alice", t0, limit+2)}
		}, []int{limit}},
		{"one attempt back every window/limit", func(l *auth.Limiter) []int {
			return []int{
				allowed(l, "alice", t0, limit),
				allowed(l, "alice", t0.Add(19*time.Second), 1),
				allowed(l, "alice", t0.Add(20*time.Second), 2),
			}
		}, []int{limit, 0, 1}},
		{"whole limit back after a window", func(l *auth.Limiter) []int {
			return []int{
				allowed(l, "alice", t0, limit),
				allowed(l, "alice", t0.Add(window), limit+1),
			}
		}, []int{limit, limit}},
		{"idle time does not bank more than the limit", func(l *auth.Limiter) []int {
			return []int{
				allowed(l, "alice", t0, 1),
				allowed(l, "alice", t0.Add(10*window), limit+1),
			}
		}, []int{1, limit}},
		{"keys are independent", func(l *auth.Limiter) []int {
			return []int{
				allowed(l, "alice", t0, limit+1),
				allowed(l, "bob", t0, limit+1),
			}
		}, []int{limit, limit}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.steps(auth.NewLimiter(limit, window))
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Fatalf("admitted per step = %v, want %v", got, tt.want)
				}
			}
		})
	}
}

func TestLimiterForgetsFullBuckets(t *testing.T) {
	l := auth.NewLimiter(limit, window)
	for i := range 1000 {
		l.Allow(fmt.Sprintf("user%d", i), t0)
	}
	// Half a window later: alice's bucket is emptied, and refills only after t0+1.5 window.
	allowed(l, "alice", t0.Add(window/2), limit)
	if got := l.Len(); got != 1001 {
		t.Fatalf("Len after 1001 keys = %d, want 1001", got)
	}

	// A window after t0 every user%d bucket is full again, so those keys are forgotten.
	if n := allowed(l, "bob", t0.Add(window), 1); n != 1 {
		t.Fatalf("bob admitted %d, want 1", n)
	}
	if got := l.Len(); got != 2 {
		t.Fatalf("Len after a window = %d, want 2 (alice and bob)", got)
	}
	// alice has regained 1.5 attempts: the sweep must not have reset her bucket.
	if n := allowed(l, "alice", t0.Add(window), limit); n != 1 {
		t.Fatalf("alice admitted %d after the sweep, want 1", n)
	}
}
