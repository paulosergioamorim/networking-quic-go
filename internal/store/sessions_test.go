package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

// storeWithUser returns a fresh store holding one user, and that user's id.
func storeWithUser(t *testing.T) (*store.Store, int64) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	id, err := st.CreateUser(context.Background(), "ana", "hash")
	if err != nil {
		t.Fatal(err)
	}
	return st, id
}

func TestSessionFindsItsUser(t *testing.T) {
	st, userID := storeWithUser(t)
	ctx := context.Background()

	token, err := st.CreateSession(ctx, userID, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	got, err := st.SessionUser(ctx, token)
	if err != nil || got != userID {
		t.Fatalf("SessionUser: got user %d, err %v; want user %d", got, err, userID)
	}
}

func TestExpiredSessionNotFound(t *testing.T) {
	st, userID := storeWithUser(t)
	ctx := context.Background()

	token, err := st.CreateSession(ctx, userID, -time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.SessionUser(ctx, token)
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("SessionUser of an expired session: got err %v, want ErrNotFound", err)
	}
}

func TestDeletedSessionNotFound(t *testing.T) {
	st, userID := storeWithUser(t)
	ctx := context.Background()

	gone, err := st.CreateSession(ctx, userID, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	kept, err := st.CreateSession(ctx, userID, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteSession(ctx, gone); err != nil {
		t.Fatal(err)
	}

	if _, err := st.SessionUser(ctx, gone); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("SessionUser of a deleted session: got err %v, want ErrNotFound", err)
	}
	if _, err := st.SessionUser(ctx, kept); err != nil {
		t.Fatalf("SessionUser of the user's other session: %v", err)
	}
}
