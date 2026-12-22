package auth

import (
	"context"
	"fmt"
)

// Semaphore bounds how many argon2 computations run at once: each allocates its
// whole memory parameter, so unbounded concurrent logins could exhaust the
// server's memory.
type Semaphore struct {
	slots chan struct{}
}

func NewSemaphore(n int) *Semaphore {
	return &Semaphore{slots: make(chan struct{}, n)}
}

// Acquire waits for a free slot or for ctx to end. Each successful Acquire
// must be paired with a Release.
func (s *Semaphore) Acquire(ctx context.Context) error {
	select {
	case s.slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("wait for hashing slot: %w", ctx.Err())
	}
}

func (s *Semaphore) Release() {
	<-s.slots
}
