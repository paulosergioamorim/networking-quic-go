package accounts_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/accounts"
	"github.com/paulosergioamorim/networking-quic-go/internal/apperr"
)

// serviceWithUser returns the service over a fresh database holding one user, and
// that user's id.
func serviceWithUser(t *testing.T) (*accounts.Service, int64) {
	t.Helper()
	svc := cheapService(t)
	id, err := svc.CreateUser(context.Background(), "ana", "hash")
	if err != nil {
		t.Fatal(err)
	}
	return svc, id
}

func TestSetAdminGrantsAndRevokes(t *testing.T) {
	svc, userID := serviceWithUser(t)
	ctx := context.Background()
	token, err := svc.CreateSession(ctx, userID, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	// The same session throughout: a change of role needs no new login.
	check := func(want bool) {
		t.Helper()
		got, err := svc.SessionUser(ctx, token)
		if err != nil || got.Admin != want {
			t.Fatalf("admin role of the session's user: got %v, err %v; want %v", got.Admin, err, want)
		}
	}

	check(false)
	for _, admin := range []bool{true, false} {
		if err := svc.SetAdmin(ctx, "ana", admin); err != nil {
			t.Fatal(err)
		}
		check(admin)
	}
}

func TestSetAdminUnknownUser(t *testing.T) {
	svc, _ := serviceWithUser(t)

	err := svc.SetAdmin(context.Background(), "bia", true)
	if !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("SetAdmin of an unknown user: got err %v, want ErrNotFound", err)
	}
}

func TestSessionFindsItsUser(t *testing.T) {
	svc, userID := serviceWithUser(t)
	ctx := context.Background()

	token, err := svc.CreateSession(ctx, userID, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.SessionUser(ctx, token)
	if err != nil || got.ID != userID {
		t.Fatalf("SessionUser: got user %d, err %v; want user %d", got.ID, err, userID)
	}
}

func TestExpiredSessionNotFound(t *testing.T) {
	svc, userID := serviceWithUser(t)
	ctx := context.Background()

	token, err := svc.CreateSession(ctx, userID, -time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.SessionUser(ctx, token)
	if !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("SessionUser of an expired session: got err %v, want ErrNotFound", err)
	}
}

func TestDeletedSessionNotFound(t *testing.T) {
	svc, userID := serviceWithUser(t)
	ctx := context.Background()

	gone, err := svc.CreateSession(ctx, userID, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	kept, err := svc.CreateSession(ctx, userID, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteSession(ctx, gone); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.SessionUser(ctx, gone); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("SessionUser of a deleted session: got err %v, want ErrNotFound", err)
	}
	if _, err := svc.SessionUser(ctx, kept); err != nil {
		t.Fatalf("SessionUser of the user's other session: %v", err)
	}
}

func TestCreateUserTakenUsername(t *testing.T) {
	svc, _ := serviceWithUser(t)
	ctx := context.Background()

	_, err := svc.CreateUser(ctx, "ana", "other hash")
	if !errors.Is(err, accounts.ErrUsernameTaken) {
		t.Fatalf("CreateUser with a taken username: got err %v, want ErrUsernameTaken", err)
	}
}

func TestSetPasswordHash(t *testing.T) {
	svc, id := serviceWithUser(t)
	ctx := context.Background()

	if err := svc.SetPasswordHash(ctx, id, "new hash"); err != nil {
		t.Fatal(err)
	}
	_, got, err := svc.PasswordHash(ctx, "ana")
	if err != nil || got != "new hash" {
		t.Fatalf("PasswordHash: got %q, err %v; want %q", got, err, "new hash")
	}
}
