package server_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/server"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

func newSite(t *testing.T) http.Handler {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return server.New(st)
}

func register(h http.Handler, username, password string) *httptest.ResponseRecorder {
	form := url.Values{"username": {username}, "password": {password}}.Encode()
	req := httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestRegisterLogsIn(t *testing.T) {
	h := newSite(t)

	rec := register(h, "ana", "correct horse battery")
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" {
		t.Fatalf("POST /register: got %d Location %q, want 303 /", rec.Code, rec.Header().Get("Location"))
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, c := range rec.Result().Cookies() {
		req.AddCookie(c)
	}
	catalog := httptest.NewRecorder()
	h.ServeHTTP(catalog, req)
	if catalog.Code != http.StatusOK {
		t.Fatalf("GET / with the cookie from register: got %d, want 200", catalog.Code)
	}
}

// wantFormError checks that rec is the login page again, showing msg.
func wantFormError(t *testing.T, rec *httptest.ResponseRecorder, code int, msg string) {
	t.Helper()
	body := rec.Body.String()
	if rec.Code != code || !strings.Contains(body, `action="/register"`) || !strings.Contains(body, msg) {
		t.Fatalf("got %d %q, want %d with the register form and %q", rec.Code, body, code, msg)
	}
	if cookies := rec.Result().Cookies(); len(cookies) != 0 {
		t.Fatalf("got cookies %v, want none", cookies)
	}
}

func TestRegisterTakenUsername(t *testing.T) {
	h := newSite(t)
	register(h, "ana", "correct horse battery")

	rec := register(h, "ana", "another long password")
	wantFormError(t, rec, http.StatusConflict, "Esse usuário já existe.")
}
