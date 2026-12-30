package accounts_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/accounts"
	"github.com/paulosergioamorim/networking-quic-go/internal/auth"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/servertest"
)

// cheapService hashes at a trivial cost.
func cheapService(t *testing.T) *accounts.Service {
	t.Helper()
	return accounts.NewService(servertest.NewStore(t).DB(), auth.Params{MemoryKiB: 64, Time: 1, Threads: 1})
}

func TestRegisterPasswordLength(t *testing.T) {
	for _, tt := range []struct {
		name, password string
		want           error
	}{
		{"empty", "", accounts.ErrPasswordTooShort},
		{"14 characters", strings.Repeat("a", 14), accounts.ErrPasswordTooShort},
		{"15 characters", strings.Repeat("a", 15), nil},
		// Characters are code points, not bytes (NIST SP 800-63B): 14 "á" take 28 bytes.
		{"14 two-byte characters", strings.Repeat("á", 14), accounts.ErrPasswordTooShort},
		{"15 two-byte characters", strings.Repeat("á", 15), nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc := cheapService(t)
			ctx := context.Background()
			if _, err := svc.Register(ctx, "ana", tt.password); !errors.Is(err, tt.want) {
				t.Fatalf("Register: got err %v, want %v", err, tt.want)
			}
			if tt.want == nil {
				return
			}
			// The rejected attempt must not have taken the username.
			if _, err := svc.Register(ctx, "ana", "correct horse battery"); err != nil {
				t.Fatalf("Register again with a long password: %v", err)
			}
		})
	}
}

func TestLogin(t *testing.T) {
	svc := cheapService(t)
	ctx := context.Background()
	if _, err := svc.Register(ctx, "ana", "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, username, password string
		want                     error
	}{
		{"right password", "ana", "correct horse battery", nil},
		{"wrong password", "ana", "not the password", accounts.ErrBadCredentials},
		{"unknown user", "bia", "not the password", accounts.ErrBadCredentials},
	} {
		t.Run(tt.name, func(t *testing.T) {
			token, err := svc.Login(ctx, tt.username, tt.password)
			if !errors.Is(err, tt.want) {
				t.Fatalf("Login: got err %v, want %v", err, tt.want)
			}
			if tt.want != nil {
				return
			}
			if _, err := svc.SessionUser(ctx, token); err != nil {
				t.Fatalf("session of the login: %v", err)
			}
		})
	}
}
