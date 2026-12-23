package server_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/server"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

// A live region is only announced if it is on the page before its text arrives.
func TestUploadResultIsALiveRegion(t *testing.T) {
	st := newStore(t)
	h := server.New(st)
	cookies := register(h, "ana", "correct horse battery").Result().Cookies()

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), `<div id="upload-result" role="status">`) {
		t.Error("the catalog has no live region waiting for the upload result")
	}
}

// signedInPage serves the page a new user with one song and one playlist gets.
func signedInPage(t *testing.T, path string) string {
	t.Helper()
	st := newStore(t)
	h := server.New(st)
	cookies := register(h, "ana", "correct horse battery").Result().Cookies()
	ctx := context.Background()
	anaID, _, err := st.PasswordHash(ctx, "ana")
	if err != nil {
		t.Fatal(err)
	}
	playlist, err := st.CreatePlaylist(ctx, anaID, "rock")
	if err != nil {
		t.Fatal(err)
	}
	song, _, err := st.AddSong(ctx, store.Song{Title: "Primeira", Mime: "audio/mpeg"}, strings.NewReader("a"), 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddToPlaylist(ctx, anaID, playlist, song); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, path, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: got %d", path, rec.Code)
	}
	return rec.Body.String()
}

// Every row has the same icon button, so the name has to say what it adds.
func TestAddButtonNamesTheSong(t *testing.T) {
	button := `aria-label="Adicionar Primeira à playlist">` + "\n\t\t\t\t\t" +
		`<svg viewBox="0 0 32 32" aria-hidden="true"><use href="/static/add.svg#icon"/></svg>`
	if !strings.Contains(signedInPage(t, "/"), button) {
		t.Error("the add button does not name its song and show the add icon")
	}
}

// The buttons that use the icon bring their own outline.
func TestAddIconIsOnlyThePlus(t *testing.T) {
	icon := signedInPage(t, "/static/add.svg")
	if !strings.Contains(icon, "<path ") || strings.Contains(icon, "<circle") {
		t.Errorf("add icon: got %q, want the plus alone", icon)
	}
}

func TestAddMenuIsADialog(t *testing.T) {
	if !strings.Contains(signedInPage(t, "/"), `<dialog id="add-to-1" class="add-menu" popover aria-label="Playlists para Primeira">`) {
		t.Error("the playlists of a song are not in a dialog element")
	}
}

func TestTablesHaveCaptions(t *testing.T) {
	for path, caption := range map[string]string{"/": "Músicas", "/playlists/1": "Faixas"} {
		if !strings.Contains(signedInPage(t, path), `<caption class="visually-hidden">`+caption+`</caption>`) {
			t.Errorf("GET %s: table has no caption %q", path, caption)
		}
	}
}

// An aria-label on an empty header cell is not read by every screen reader.
func TestActionsColumnHeaderHasText(t *testing.T) {
	want := `<th scope="col" class="col-actions"><span class="visually-hidden">Ações</span></th>`
	if !strings.Contains(signedInPage(t, "/playlists/1"), want) {
		t.Error("the actions column header has no text")
	}
}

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
