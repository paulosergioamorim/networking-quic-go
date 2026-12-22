package server_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/auth"
	"github.com/paulosergioamorim/networking-quic-go/internal/server"
)

func logIn(h http.Handler, username, password string) *httptest.ResponseRecorder {
	form := url.Values{"username": {username}, "password": {password}}.Encode()
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestLoginRejected(t *testing.T) {
	h := newSite(t)
	register(h, "ana", "correct horse battery")

	wrongPassword := logIn(h, "ana", "not the password")
	unknownUser := logIn(h, "bia", "not the password")

	wantFormError(t, wrongPassword, http.StatusUnauthorized, "Usuário ou senha inválidos.")
	login, _, _ := strings.Cut(wrongPassword.Body.String(), `action="/register"`)
	if !strings.Contains(login, "Usuário ou senha inválidos.") {
		t.Fatalf("error is not on the login form: %q", wrongPassword.Body.String())
	}
	// Any difference would tell which usernames exist.
	if unknownUser.Code != wrongPassword.Code || unknownUser.Body.String() != wrongPassword.Body.String() {
		t.Fatalf("unknown user got %d %q, wrong password got %d %q",
			unknownUser.Code, unknownUser.Body.String(), wrongPassword.Code, wrongPassword.Body.String())
	}
}

func TestLoginRehashesWeakHash(t *testing.T) {
	st := newStore(t)
	// Two servers over one database, as after a restart with stronger parameters.
	weak := auth.Params{MemoryKiB: 8 * 1024, Time: 1, Threads: 1}
	register(server.New(st, server.WithHashParams(weak)), "ana", "correct horse battery")
	h := server.New(st)

	// The second login proves the new hash still matches the password.
	for range 2 {
		if rec := logIn(h, "ana", "correct horse battery"); rec.Code != http.StatusSeeOther {
			t.Fatalf("POST /login: got %d, want 303", rec.Code)
		}
	}

	_, hash, err := st.PasswordHash(context.Background(), "ana")
	if err != nil {
		t.Fatal(err)
	}
	if stale, err := auth.NeedsRehash(hash, auth.DefaultParams); err != nil || stale {
		t.Fatalf("hash after login: %q, stale %v, err %v; want current parameters", hash, stale, err)
	}
}
