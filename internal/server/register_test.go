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
	return server.New(newStore(t))
}

func newStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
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

func TestRegisterPasswordLength(t *testing.T) {
	tests := []struct {
		name, password string
		accepted       bool
	}{
		{"empty", "", false},
		{"14 characters", strings.Repeat("a", 14), false},
		{"15 characters", strings.Repeat("a", 15), true},
		// Characters are code points, not bytes (NIST SP 800-63B): 14 "á" take 28 bytes.
		{"14 two-byte characters", strings.Repeat("á", 14), false},
		{"15 two-byte characters", strings.Repeat("á", 15), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newSite(t)

			rec := register(h, "ana", tt.password)
			if tt.accepted {
				if rec.Code != http.StatusSeeOther {
					t.Fatalf("got %d %q, want 303", rec.Code, rec.Body.String())
				}
				return
			}
			wantFormError(t, rec, http.StatusUnprocessableEntity, "A senha precisa de pelo menos 15 caracteres.")
			// The rejected attempt must not have taken the username.
			if rec := register(h, "ana", "correct horse battery"); rec.Code != http.StatusSeeOther {
				t.Fatalf("register again with a long password: got %d, want 303", rec.Code)
			}
		})
	}
}
