package accounts_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/auth"
	"github.com/paulosergioamorim/networking-quic-go/internal/server"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/servertest"
)

// The alert is missed by some screen readers on a freshly loaded page, so the
// fields point to it too.
func TestFormErrorDescribesItsFields(t *testing.T) {
	h := server.New(servertest.NewStore(t))
	servertest.Register(h, "ana", "correct horse battery")

	for _, tt := range []struct{ path, id string }{
		{"/login", "login-error"},
		{"/register", "register-error"},
	} {
		form := url.Values{"username": {"ana"}, "password": {"a wrong but long password"}}
		req := httptest.NewRequest(http.MethodPost, tt.path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		body := rec.Body.String()

		if !strings.Contains(body, `id="`+tt.id+`"`) {
			t.Errorf("%s: no error with id %q", tt.path, tt.id)
		}
		if got := strings.Count(body, `aria-describedby="`+tt.id+`"`); got != 2 {
			t.Errorf("%s: %d fields described by the error, want 2", tt.path, got)
		}
	}
}

func logIn(h http.Handler, username, password string) *httptest.ResponseRecorder {
	form := url.Values{"username": {username}, "password": {password}}.Encode()
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestLoginRejected(t *testing.T) {
	h := servertest.NewSite(t)
	servertest.Register(h, "ana", "correct horse battery")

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
	st := servertest.NewStore(t)
	// Two servers over one database, as after a restart with stronger parameters.
	weak := auth.Params{MemoryKiB: 8 * 1024, Time: 1, Threads: 1}
	servertest.Register(server.New(st, server.WithHashParams(weak)), "ana", "correct horse battery")
	h := server.New(st)

	// The second login proves the new hash still matches the password.
	for range 2 {
		if rec := logIn(h, "ana", "correct horse battery"); rec.Code != http.StatusSeeOther {
			t.Fatalf("POST /login: got %d, want 303", rec.Code)
		}
	}

	_, hash, err := servertest.Accounts(st).PasswordHash(context.Background(), "ana")
	if err != nil {
		t.Fatal(err)
	}
	if stale, err := auth.NeedsRehash(hash, auth.DefaultParams); err != nil || stale {
		t.Fatalf("hash after login: %q, stale %v, err %v; want current parameters", hash, stale, err)
	}
}

func TestSessionCookieAttributes(t *testing.T) {
	h := servertest.NewSite(t)

	for name, cookies := range map[string][]*http.Cookie{
		"register": servertest.Register(h, "ana", "correct horse battery").Result().Cookies(),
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
	h := servertest.NewSite(t)
	session := servertest.Register(h, "ana", "correct horse battery").Result().Cookies()[0]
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
	h := servertest.WithSession(t, servertest.NewSite(t))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if want := `<form method="post" action="/logout"`; !strings.Contains(rec.Body.String(), want) {
		t.Fatalf("catalog has no %q: %s", want, rec.Body.String())
	}
}

func TestRegisterLogsIn(t *testing.T) {
	h := servertest.NewSite(t)

	rec := servertest.Register(h, "ana", "correct horse battery")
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
	h := servertest.NewSite(t)
	servertest.Register(h, "ana", "correct horse battery")

	rec := servertest.Register(h, "ana", "another long password")
	wantFormError(t, rec, http.StatusConflict, "Esse usuário já existe.")
}

func TestRegisterShortPassword(t *testing.T) {
	rec := servertest.Register(servertest.NewSite(t), "ana", "14 characters.")
	wantFormError(t, rec, http.StatusUnprocessableEntity, "A senha precisa de pelo menos 15 caracteres.")
}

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
