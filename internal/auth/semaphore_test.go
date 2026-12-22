package auth_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/auth"
)

func TestSemaphoreAdmitsAtMostN(t *testing.T) {
	const n = 10
	sem := auth.NewSemaphore(n)
	for i := range n {
		if err := sem.Acquire(context.Background()); err != nil {
			t.Fatalf("Acquire %d of %d: %v", i+1, n, err)
		}
	}

	// With every slot taken only the context can end the wait, so the outcome
	// does not depend on timing.
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := sem.Acquire(cancelled); !errors.Is(err, context.Canceled) {
		t.Fatalf("Acquire beyond %d: got %v, want context.Canceled", n, err)
	}

	sem.Release()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := sem.Acquire(ctx); err != nil {
		t.Fatalf("Acquire after Release: %v", err)
	}
}
