package server_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/server"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

func TestAdminRoutesHiddenFromOthers(t *testing.T) {
	st := newStore(t)
	h := server.New(st)
	cookie := register(h, "ana", "correct horse battery").Result().Cookies()[0]
	get := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	unknown := get("/no-such-page")

	// Indistinguishable from a page that does not exist, "/admin" included:
	// a redirect to "/admin/" would give it away.
	for _, path := range []string{"/admin", "/admin/", "/admin/no-such-page"} {
		if rec := get(path); rec.Code != http.StatusNotFound || rec.Body.String() != unknown.Body.String() {
			t.Errorf("GET %s as a user: got %d, want the 404 page", path, rec.Code)
		}
	}

	if err := st.SetAdmin(context.Background(), "ana", true); err != nil {
		t.Fatal(err)
	}
	// The same session: the role is read on each request.
	if rec := get("/admin/"); rec.Code != http.StatusOK {
		t.Errorf("GET /admin/ as an admin: got %d, want 200", rec.Code)
	}
	if rec := get("/admin/no-such-page"); rec.Code != http.StatusNotFound {
		t.Errorf("GET /admin/no-such-page as an admin: got %d, want 404", rec.Code)
	}
}

func TestAdminUpdatesSong(t *testing.T) {
	st := newStore(t)
	h := server.New(st)
	admin := register(h, "ana", "correct horse battery").Result().Cookies()[0]
	user := register(h, "bia", "correct horse battery").Result().Cookies()[0]
	ctx := context.Background()
	if err := st.SetAdmin(ctx, "ana", true); err != nil {
		t.Fatal(err)
	}
	id, _, err := st.AddSong(ctx, store.Song{Title: "faixa01", Artist: "desconhecido", Mime: "audio/mpeg"}, strings.NewReader("a"), 1)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/admin/songs/%d", id)

	// Each step starts from what the previous ones left.
	steps := []struct {
		name       string
		cookie     *http.Cookie
		path       string
		form       url.Values
		wantCode   int
		wantTitle  string
		wantArtist string
	}{
		{"not an admin", user, path, url.Values{"title": {"x"}}, http.StatusNotFound, "faixa01", "desconhecido"},
		{"both fields", admin, path, url.Values{"title": {" Aquarela "}, "artist": {"Toquinho"}}, http.StatusNoContent, "Aquarela", "Toquinho"},
		{"title only", admin, path, url.Values{"title": {"O Caderno"}}, http.StatusNoContent, "O Caderno", "Toquinho"},
		{"artist only", admin, path, url.Values{"artist": {"Chico"}}, http.StatusNoContent, "O Caderno", "Chico"},
		{"artist cleared", admin, path, url.Values{"artist": {""}}, http.StatusNoContent, "O Caderno", ""},
		{"blank title", admin, path, url.Values{"title": {"  "}, "artist": {"x"}}, http.StatusUnprocessableEntity, "O Caderno", ""},
		{"unknown song", admin, fmt.Sprintf("/admin/songs/%d", id+1), url.Values{"title": {"x"}}, http.StatusNotFound, "O Caderno", ""},
		{"id not a number", admin, "/admin/songs/abc", url.Values{"title": {"x"}}, http.StatusNotFound, "O Caderno", ""},
	}
	for _, step := range steps {
		req := httptest.NewRequest(http.MethodPatch, step.path, strings.NewReader(step.form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(step.cookie)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != step.wantCode {
			t.Errorf("%s: got %d, want %d", step.name, rec.Code, step.wantCode)
		}
		song, err := st.Song(ctx, id)
		if err != nil || song.Title != step.wantTitle || song.Artist != step.wantArtist {
			t.Errorf("%s: stored %q by %q, err %v; want %q by %q", step.name, song.Title, song.Artist, err, step.wantTitle, step.wantArtist)
		}
	}
}

func TestCatalogEditingOfferedToAdminsOnly(t *testing.T) {
	st := newStore(t)
	h := server.New(st)
	admin := register(h, "ana", "correct horse battery").Result().Cookies()[0]
	user := register(h, "bia", "correct horse battery").Result().Cookies()[0]
	ctx := context.Background()
	if err := st.SetAdmin(ctx, "ana", true); err != nil {
		t.Fatal(err)
	}
	id, _, err := st.AddSong(ctx, store.Song{Title: "faixa01", Mime: "audio/mpeg"}, strings.NewReader("a"), 1)
	if err != nil {
		t.Fatal(err)
	}
	catalog := func(cookie *http.Cookie) string {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Body.String()
	}
	edit := fmt.Sprintf(`hx-patch="/admin/songs/%d"`, id)

	if page := catalog(admin); strings.Count(page, edit) != 2 {
		t.Errorf("admin's catalog: want title and artist editable, got %q", page)
	}
	if page := catalog(user); strings.Contains(page, "hx-patch") {
		t.Errorf("user's catalog offers editing: %q", page)
	}
}
