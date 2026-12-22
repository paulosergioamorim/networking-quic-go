package server_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/server"
)

func TestCreateAndListOwnPlaylists(t *testing.T) {
	h := newCheapSite(t)
	ana := register(h, "ana", "correct horse battery").Result().Cookies()
	bia := register(h, "bia", "correct horse battery").Result().Cookies()

	send := func(cookies []*http.Cookie, method, path string, form url.Values) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	created := send(ana, http.MethodPost, "/playlists", url.Values{"name": {"Rock de estrada"}})
	if created.Code != http.StatusSeeOther || created.Header().Get("Location") != "/playlists" {
		t.Fatalf("POST /playlists: got %d Location %q, want 303 /playlists", created.Code, created.Header().Get("Location"))
	}
	send(bia, http.MethodPost, "/playlists", url.Values{"name": {"Samba de roda"}})

	page := send(ana, http.MethodGet, "/playlists", nil)
	body := page.Body.String()
	if page.Code != http.StatusOK || !strings.Contains(body, "Rock de estrada") || strings.Contains(body, "Samba de roda") {
		t.Fatalf("GET /playlists as ana: got %d %q, want 200 with only ana's playlist", page.Code, body)
	}
	if catalog := send(ana, http.MethodGet, "/", nil); !strings.Contains(catalog.Body.String(), `href="/playlists"`) {
		t.Errorf("catalog does not link to /playlists: %q", catalog.Body.String())
	}
}

func TestCreatePlaylistWithoutName(t *testing.T) {
	st := newStore(t)
	h := server.New(st)
	session := register(h, "ana", "correct horse battery").Result().Cookies()

	for _, name := range []string{"", "   "} {
		req := httptest.NewRequest(http.MethodPost, "/playlists", strings.NewReader(url.Values{"name": {name}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		for _, c := range session {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		body := rec.Body.String()
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(body, `action="/playlists"`) ||
			!strings.Contains(body, "Dê um nome à playlist.") {
			t.Fatalf("name %q: got %d %q, want 422 with the playlist form and the error", name, rec.Code, body)
		}
	}

	id, _, err := st.PasswordHash(context.Background(), "ana")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := st.Playlists(context.Background(), id); err != nil || len(got) != 0 {
		t.Errorf("Playlists after rejected names: got %+v, err %v; want none", got, err)
	}
}
