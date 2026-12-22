package server_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSessionCookieAttributes(t *testing.T) {
	h := newSite(t)

	for name, cookies := range map[string][]*http.Cookie{
		"register": register(h, "ana", "correct horse battery").Result().Cookies(),
		"login":    logIn(h, "ana", "correct horse battery").Result().Cookies(),
	} {
		if len(cookies) != 1 {
			t.Fatalf("%s: got cookies %v, want one", name, cookies)
		}
		if c := cookies[0]; !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
			t.Errorf("%s: got cookie %q, want HttpOnly, Secure and SameSite=Lax", name, c)
		}
	}
}

func TestLogoutEndsSession(t *testing.T) {
	h := newSite(t)
	session := register(h, "ana", "correct horse battery").Result().Cookies()[0]
	do := func(method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.AddCookie(session)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	rec := do(http.MethodPost, "/logout")
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
		t.Fatalf("POST /logout: got %d Location %q, want 303 /login", rec.Code, rec.Header().Get("Location"))
	}
	cleared := rec.Result().Cookies()
	if len(cleared) != 1 || cleared[0].Name != session.Name || cleared[0].MaxAge >= 0 {
		t.Fatalf("POST /logout: got cookies %v, want %q expired", cleared, session.Name)
	}
	// The token must be dead on the server too, not only forgotten by the browser.
	if rec := do(http.MethodGet, "/"); rec.Code != http.StatusSeeOther {
		t.Fatalf("GET / with the old cookie: got %d, want 303", rec.Code)
	}
}

func TestCatalogOffersLogout(t *testing.T) {
	h := withSession(t, newSite(t))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if want := `<form method="post" action="/logout"`; !strings.Contains(rec.Body.String(), want) {
		t.Fatalf("catalog has no %q: %s", want, rec.Body.String())
	}
}
