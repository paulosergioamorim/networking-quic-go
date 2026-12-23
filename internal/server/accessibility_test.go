package server_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/server"
)

// The alert is missed by some screen readers on a freshly loaded page, so the
// fields point to it too.
func TestFormErrorDescribesItsFields(t *testing.T) {
	h := server.New(newStore(t))
	register(h, "ana", "correct horse battery")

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
