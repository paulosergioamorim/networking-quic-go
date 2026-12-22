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

// htmx's requests are XHRs, which follow a 303 by themselves and would put the
// login page inside the current one.
func TestExpiredSessionSendsHTMXToLogin(t *testing.T) {
	h := newSite(t)
	for _, tt := range []struct {
		name     string
		htmx     bool
		code     int
		redirect string // HX-Redirect
		location string
	}{
		{"htmx", true, http.StatusUnauthorized, "/login", ""},
		{"browser", false, http.StatusSeeOther, "", "/login"},
	} {
		req := httptest.NewRequest(http.MethodGet, "/playlists", nil)
		req.AddCookie(&http.Cookie{Name: "session", Value: "expired"})
		if tt.htmx {
			req.Header.Set("HX-Request", "true")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tt.code || rec.Header().Get("HX-Redirect") != tt.redirect || rec.Header().Get("Location") != tt.location {
			t.Errorf("%s: got %d HX-Redirect %q Location %q, want %d %q %q", tt.name, rec.Code,
				rec.Header().Get("HX-Redirect"), rec.Header().Get("Location"), tt.code, tt.redirect, tt.location)
		}
	}
}
