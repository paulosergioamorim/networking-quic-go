package session_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/server/servertest"
)

// htmx's requests are XHRs, which follow a 303 by themselves and would put the
// login page inside the current one.
func TestExpiredSessionSendsHTMXToLogin(t *testing.T) {
	h := servertest.NewSite(t)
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

const tooMany = "Muitas tentativas. Aguarde um minuto."

// postFrom posts credentials to path as a client at addr ("ip:port").
func postFrom(h http.Handler, addr, path, username string) *httptest.ResponseRecorder {
	form := url.Values{"username": {username}, "password": {"not the password"}}.Encode()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.RemoteAddr = addr
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestRateLimitPerIP(t *testing.T) {
	h := servertest.NewCheapSite(t)

	for i := range 10 {
		// A new connection each time: the port must not be part of the key.
		addr := fmt.Sprintf("192.0.2.1:%d", 1000+i)
		if rec := postFrom(h, addr, "/login", fmt.Sprintf("user%d", i)); rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: got %d, want 401", i+1, rec.Code)
		}
	}
	for _, path := range []string{"/login", "/register"} {
		wantFormError(t, postFrom(h, "192.0.2.1:2000", path, "other"), http.StatusTooManyRequests, tooMany)
	}
	if rec := postFrom(h, "192.0.2.2:1000", "/login", "other"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("another IP: got %d, want 401", rec.Code)
	}
}

func TestRateLimitPerUsername(t *testing.T) {
	h := servertest.NewCheapSite(t)

	// Each attempt from its own IP, so only the username can be the limit.
	for i := range 5 {
		addr := fmt.Sprintf("192.0.2.%d:1000", i+1)
		if rec := postFrom(h, addr, "/login", "ana"); rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: got %d, want 401", i+1, rec.Code)
		}
	}
	for _, path := range []string{"/login", "/register"} {
		wantFormError(t, postFrom(h, "198.51.100.1:1000", path, "ana"), http.StatusTooManyRequests, tooMany)
	}
	if rec := postFrom(h, "198.51.100.1:1000", "/login", "bia"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("another username: got %d, want 401", rec.Code)
	}
}
