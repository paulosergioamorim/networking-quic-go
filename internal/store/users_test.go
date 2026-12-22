package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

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
