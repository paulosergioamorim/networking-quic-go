package auth_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/auth"
)

func TestHasherWaitsForSemaphore(t *testing.T) {
	sem := auth.NewSemaphore(1)
	h := auth.NewHasher(auth.DefaultParams, sem)
	encoded, err := h.Hash(context.Background(), "password")
	if err != nil {
		t.Fatal(err)
	}

	if err := sem.Acquire(context.Background()); err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := h.Hash(cancelled, "password"); !errors.Is(err, context.Canceled) {
		t.Errorf("Hash with every slot taken: got %v, want context.Canceled", err)
	}
	if _, err := h.Verify(cancelled, "password", encoded); !errors.Is(err, context.Canceled) {
		t.Errorf("Verify with every slot taken: got %v, want context.Canceled", err)
	}
	sem.Release()

	if ok, err := h.Verify(context.Background(), "password", encoded); !ok || err != nil {
		t.Fatalf("Verify with a free slot = %v, %v; want true, nil", ok, err)
	}
	// Hash and Verify must hand their slot back.
	ctx, cancelWait := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelWait()
	if err := sem.Acquire(ctx); err != nil {
		t.Fatalf("slot not released after Hash and Verify: %v", err)
	}
}

func TestVerifyMissingCostsASlot(t *testing.T) {
	sem := auth.NewSemaphore(1)
	h := auth.NewHasher(auth.DefaultParams, sem)

	if err := h.VerifyMissing(context.Background(), "password"); err != nil {
		t.Fatalf("VerifyMissing with a free slot: %v", err)
	}

	if err := sem.Acquire(context.Background()); err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := h.VerifyMissing(cancelled, "password"); !errors.Is(err, context.Canceled) {
		t.Errorf("VerifyMissing with every slot taken: got %v, want context.Canceled", err)
	}
}

func TestHasherNeedsRehashBelowItsParams(t *testing.T) {
	weak := auth.Params{MemoryKiB: 8 * 1024, Time: 1, Threads: 1}
	encoded, err := auth.Hash("password", weak)
	if err != nil {
		t.Fatal(err)
	}

	for _, tt := range []struct {
		params auth.Params
		want   bool
	}{{weak, false}, {auth.DefaultParams, true}} {
		got, err := auth.NewHasher(tt.params, auth.NewSemaphore(1)).NeedsRehash(encoded)
		if err != nil || got != tt.want {
			t.Errorf("NeedsRehash under %+v: got %v, err %v; want %v", tt.params, got, err, tt.want)
		}
	}
}
