package server_test

import (
	"net/http"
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
