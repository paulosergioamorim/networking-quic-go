package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

func TestSetAdminGrantsAndRevokes(t *testing.T) {
	st, userID := storeWithUser(t)
	ctx := context.Background()
	token, err := st.CreateSession(ctx, userID, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	// The same session throughout: a change of role needs no new login.
	check := func(want bool) {
		t.Helper()
		got, err := st.SessionUser(ctx, token)
		if err != nil || got.Admin != want {
			t.Fatalf("admin role of the session's user: got %v, err %v; want %v", got.Admin, err, want)
		}
	}

	check(false)
	for _, admin := range []bool{true, false} {
		if err := st.SetAdmin(ctx, "ana", admin); err != nil {
			t.Fatal(err)
		}
		check(admin)
	}
}

func TestSetAdminUnknownUser(t *testing.T) {
	st, _ := storeWithUser(t)

	err := st.SetAdmin(context.Background(), "bia", true)
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("SetAdmin of an unknown user: got err %v, want ErrNotFound", err)
	}
}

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
	if err != nil || got.ID != userID {
		t.Fatalf("SessionUser: got user %d, err %v; want user %d", got.ID, err, userID)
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

func TestCreateUserTakenUsername(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ctx := context.Background()

	if _, err := st.CreateUser(ctx, "ana", "hash"); err != nil {
		t.Fatal(err)
	}
	_, err = st.CreateUser(ctx, "ana", "other hash")
	if !errors.Is(err, store.ErrUsernameTaken) {
		t.Fatalf("CreateUser with a taken username: got err %v, want ErrUsernameTaken", err)
	}
}

func TestSetPasswordHash(t *testing.T) {
	st, id := storeWithUser(t)
	ctx := context.Background()

	if err := st.SetPasswordHash(ctx, id, "new hash"); err != nil {
		t.Fatal(err)
	}
	_, got, err := st.PasswordHash(ctx, "ana")
	if err != nil || got != "new hash" {
		t.Fatalf("PasswordHash: got %q, err %v; want %q", got, err, "new hash")
	}
}
