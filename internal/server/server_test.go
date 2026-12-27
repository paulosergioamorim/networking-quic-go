package server_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/server"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/servertest"
)

// confirm.js shows the question of hx-confirm in this dialog instead of the one
// of the browser. It is outside #content, so it survives the swaps.
func TestPagesHaveAConfirmationDialog(t *testing.T) {
	h := servertest.WithSession(t, server.New(servertest.NewStore(t)))
	for _, path := range []string{"/", "/playlists", "/uploads"} {
		body := servertest.Send(t, h, http.MethodGet, path, nil)
		for _, want := range []string{`<dialog id="confirm"`, `<script src="/static/confirm.js"`} {
			if !strings.Contains(body, want) {
				t.Errorf("%s lacks %s", path, want)
			}
		}
	}
}

func TestHTMXServedFromBinary(t *testing.T) {
	st, _ := servertest.StoreWithSong(t, []byte("ID3\x04fake mp3 bytes"))
	h := servertest.WithSession(t, server.New(st))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/static/htmx.min.js", nil))
	if rec.Code != http.StatusOK ||
		!strings.Contains(rec.Header().Get("Content-Type"), "javascript") ||
		!strings.HasPrefix(rec.Body.String(), "var htmx=") {
		t.Fatalf("GET /static/htmx.min.js: got %d %q %.20q, want 200 javascript htmx",
			rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
}

func TestNotFoundPage(t *testing.T) {
	st, id := servertest.StoreWithSong(t, []byte("ID3\x04fake mp3 bytes"))
	h := servertest.WithSession(t, server.New(st))

	for _, path := range []string{"/no-such-page", fmt.Sprintf("/player?song=%d", id+1)} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		body := rec.Body.String()
		if rec.Code != http.StatusNotFound ||
			!strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") ||
			!strings.Contains(body, `<a href="/"`) {
			t.Errorf("GET %s: got %d %q, want 404 text/html with a link to /:\n%s",
				path, rec.Code, rec.Header().Get("Content-Type"), body)
		}
	}
}
