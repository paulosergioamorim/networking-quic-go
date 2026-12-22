package server_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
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
