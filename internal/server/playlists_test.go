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

func TestPlaylistPageOnlyForItsOwner(t *testing.T) {
	st := newStore(t)
	h := server.New(st)
	ana := register(h, "ana", "correct horse battery").Result().Cookies()
	bia := register(h, "bia", "correct horse battery").Result().Cookies()
	ctx := context.Background()
	anaID, _, err := st.PasswordHash(ctx, "ana")
	if err != nil {
		t.Fatal(err)
	}
	playlist, err := st.CreatePlaylist(ctx, anaID, "Rock de estrada")
	if err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"Primeira", "Segunda"} {
		song, _, err := st.AddSong(ctx, store.Song{Title: title, Mime: "audio/mpeg"}, strings.NewReader(title), int64(len(title)))
		if err != nil {
			t.Fatal(err)
		}
		if err := st.AddToPlaylist(ctx, anaID, playlist, song); err != nil {
			t.Fatal(err)
		}
	}

	get := func(cookies []*http.Cookie, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	path := fmt.Sprintf("/playlists/%d", playlist)

	page := get(ana, path)
	body := page.Body.String()
	first, second := strings.Index(body, "Primeira"), strings.Index(body, "Segunda")
	if page.Code != http.StatusOK || !strings.Contains(body, "Rock de estrada") || first < 0 || second < first {
		t.Fatalf("GET %s as its owner: got %d %q, want 200 with the name and both songs in order", path, page.Code, body)
	}
	if list := get(ana, "/playlists").Body.String(); !strings.Contains(list, `href="`+path+`"`) {
		t.Errorf("/playlists does not link to %s: %q", path, list)
	}

	// Someone else's playlist must look exactly like one that does not exist.
	missing := get(bia, fmt.Sprintf("/playlists/%d", playlist+1))
	for _, p := range []string{path, "/playlists/abc"} {
		rec := get(bia, p)
		if rec.Code != http.StatusNotFound || rec.Body.String() != missing.Body.String() {
			t.Errorf("GET %s as another user: got %d %q, want the 404 page", p, rec.Code, rec.Body.String())
		}
	}
}

func TestAddSongToPlaylistFromCatalog(t *testing.T) {
	st := newStore(t)
	h := server.New(st)
	ana := register(h, "ana", "correct horse battery").Result().Cookies()
	bia := register(h, "bia", "correct horse battery").Result().Cookies()
	ctx := context.Background()
	anaID, _, err := st.PasswordHash(ctx, "ana")
	if err != nil {
		t.Fatal(err)
	}
	playlist, err := st.CreatePlaylist(ctx, anaID, "Rock de estrada")
	if err != nil {
		t.Fatal(err)
	}
	song, _, err := st.AddSong(ctx, store.Song{Title: "Primeira", Mime: "audio/mpeg"}, strings.NewReader("a"), 1)
	if err != nil {
		t.Fatal(err)
	}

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
	path := fmt.Sprintf("/songs/%d/playlists", song)
	chosen := url.Values{"playlist": {fmt.Sprint(playlist)}}

	catalog := send(ana, http.MethodGet, "/", nil).Body.String()
	option := fmt.Sprintf(`<button name="playlist" value="%d">Rock de estrada</button>`, playlist)
	if !strings.Contains(catalog, `hx-post="`+path+`"`) || !strings.Contains(catalog, option) {
		t.Errorf("ana's catalog offers no way to add to the playlist: %q", catalog)
	}
	if others := send(bia, http.MethodGet, "/", nil).Body.String(); strings.Contains(others, "Rock de estrada") || strings.Contains(others, `hx-post="`+path+`"`) {
		t.Errorf("bia's catalog, with no playlists of her own: %q", others)
	}

	added := send(ana, http.MethodPost, path, chosen)
	if added.Code != http.StatusOK || !strings.Contains(added.Body.String(), "Adicionada a Rock de estrada") {
		t.Errorf("POST %s: got %d %q, want 200 naming the playlist", path, added.Code, added.Body.String())
	}

	rejected := []struct {
		name    string
		cookies []*http.Cookie
		path    string
		form    url.Values
	}{
		{"another user's playlist", bia, path, chosen},
		{"unknown song", ana, fmt.Sprintf("/songs/%d/playlists", song+1), chosen},
		{"song id not a number", ana, "/songs/abc/playlists", chosen},
		{"no playlist chosen", ana, path, url.Values{}},
	}
	for _, tt := range rejected {
		if rec := send(tt.cookies, http.MethodPost, tt.path, tt.form); rec.Code != http.StatusNotFound {
			t.Errorf("%s: got %d, want 404", tt.name, rec.Code)
		}
	}

	songs, err := st.PlaylistSongs(ctx, anaID, playlist)
	if err != nil || len(songs) != 1 || songs[0].ID != song {
		t.Errorf("PlaylistSongs: got %+v, err %v; want the one added song", songs, err)
	}
}

func TestRemoveTrackFromPlaylistPage(t *testing.T) {
	st := newStore(t)
	h := server.New(st)
	ana := register(h, "ana", "correct horse battery").Result().Cookies()
	bia := register(h, "bia", "correct horse battery").Result().Cookies()
	ctx := context.Background()
	anaID, _, err := st.PasswordHash(ctx, "ana")
	if err != nil {
		t.Fatal(err)
	}
	playlist, err := st.CreatePlaylist(ctx, anaID, "Rock de estrada")
	if err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"Primeira", "Segunda"} {
		song, _, err := st.AddSong(ctx, store.Song{Title: title, Mime: "audio/mpeg"}, strings.NewReader(title), int64(len(title)))
		if err != nil {
			t.Fatal(err)
		}
		if err := st.AddToPlaylist(ctx, anaID, playlist, song); err != nil {
			t.Fatal(err)
		}
	}

	send := func(cookies []*http.Cookie, method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	tracks := fmt.Sprintf("/playlists/%d/tracks/", playlist)

	page := send(ana, http.MethodGet, fmt.Sprintf("/playlists/%d", playlist)).Body.String()
	if !strings.Contains(page, `hx-delete="`+tracks+`0"`) || !strings.Contains(page, `hx-delete="`+tracks+`1"`) {
		t.Errorf("playlist page offers no way to remove each track: %q", page)
	}

	rejected := []struct {
		name    string
		cookies []*http.Cookie
		path    string
	}{
		{"another user", bia, tracks + "0"},
		{"past the end", ana, tracks + "2"},
		{"position not a number", ana, tracks + "abc"},
		{"playlist id not a number", ana, "/playlists/abc/tracks/0"},
	}
	for _, tt := range rejected {
		if rec := send(tt.cookies, http.MethodDelete, tt.path); rec.Code != http.StatusNotFound {
			t.Errorf("%s: got %d, want 404", tt.name, rec.Code)
		}
	}

	removed := send(ana, http.MethodDelete, tracks+"0")
	body := removed.Body.String()
	if removed.Code != http.StatusOK || strings.Contains(body, "Primeira") || !strings.Contains(body, "Segunda") {
		t.Errorf("DELETE %s0: got %d %q, want 200 with the page without the first track", tracks, removed.Code, body)
	}
}

func TestMoveTrackOfPlaylist(t *testing.T) {
	st := newStore(t)
	h := server.New(st)
	ana := register(h, "ana", "correct horse battery").Result().Cookies()
	bia := register(h, "bia", "correct horse battery").Result().Cookies()
	ctx := context.Background()
	anaID, _, err := st.PasswordHash(ctx, "ana")
	if err != nil {
		t.Fatal(err)
	}
	playlist, err := st.CreatePlaylist(ctx, anaID, "Rock de estrada")
	if err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"a", "b", "c"} {
		song, _, err := st.AddSong(ctx, store.Song{Title: title, Mime: "audio/mpeg"}, strings.NewReader(title), 1)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.AddToPlaylist(ctx, anaID, playlist, song); err != nil {
			t.Fatal(err)
		}
	}

	move := func(cookies []*http.Cookie, path string, form url.Values) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	path := fmt.Sprintf("/playlists/%d/tracks/0/move", playlist)
	to := func(v string) url.Values { return url.Values{"to": {v}} }

	rejected := []struct {
		name    string
		cookies []*http.Cookie
		path    string
		form    url.Values
	}{
		{"another user", bia, path, to("2")},
		{"from past the end", ana, fmt.Sprintf("/playlists/%d/tracks/3/move", playlist), to("0")},
		{"to past the end", ana, path, to("3")},
		{"from not a number", ana, fmt.Sprintf("/playlists/%d/tracks/abc/move", playlist), to("0")},
		{"no destination", ana, path, url.Values{}},
		{"playlist id not a number", ana, "/playlists/abc/tracks/0/move", to("2")},
	}
	for _, tt := range rejected {
		if rec := move(tt.cookies, tt.path, tt.form); rec.Code != http.StatusNotFound {
			t.Errorf("%s: got %d, want 404", tt.name, rec.Code)
		}
	}

	moved := move(ana, path, to("2"))
	if moved.Code != http.StatusOK || !strings.Contains(moved.Body.String(), `id="content"`) {
		t.Errorf("POST %s: got %d %q, want 200 with the updated page", path, moved.Code, moved.Body.String())
	}
	if got := titles(t, st, anaID, playlist); got != "bca" {
		t.Errorf("playlist after moving 0 to 2: got %q, want %q", got, "bca")
	}
}

// titles concatenates the song titles of a playlist in playing order.
func titles(t *testing.T, st *store.Store, userID, playlistID int64) string {
	t.Helper()
	songs, err := st.PlaylistSongs(context.Background(), userID, playlistID)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, song := range songs {
		b.WriteString(song.Title)
	}
	return b.String()
}

func TestRenamePlaylist(t *testing.T) {
	st := newStore(t)
	h := server.New(st)
	ana := register(h, "ana", "correct horse battery").Result().Cookies()
	bia := register(h, "bia", "correct horse battery").Result().Cookies()
	ctx := context.Background()
	anaID, _, err := st.PasswordHash(ctx, "ana")
	if err != nil {
		t.Fatal(err)
	}
	playlist, err := st.CreatePlaylist(ctx, anaID, "Rock")
	if err != nil {
		t.Fatal(err)
	}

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
	path := fmt.Sprintf("/playlists/%d", playlist)
	name := func(v string) url.Values { return url.Values{"name": {v}} }

	if page := send(ana, http.MethodGet, path, nil).Body.String(); !strings.Contains(page, `hx-put="`+path+`"`) {
		t.Errorf("playlist page offers no way to rename it: %q", page)
	}

	steps := []struct {
		name     string
		cookies  []*http.Cookie
		path     string
		newName  string
		wantCode int
		wantBody string
		wantName string
	}{
		{"owner", ana, path, "  Metal ", http.StatusOK, `value="Metal"`, "Metal"},
		{"blank", ana, path, "   ", http.StatusUnprocessableEntity, "Dê um nome à playlist.", "Metal"},
		{"another user", bia, path, "Samba", http.StatusNotFound, "", "Metal"},
		{"another user, blank", bia, path, "", http.StatusNotFound, "", "Metal"},
		{"id not a number", ana, "/playlists/abc", "Samba", http.StatusNotFound, "", "Metal"},
	}
	for _, step := range steps {
		rec := send(step.cookies, http.MethodPut, step.path, name(step.newName))
		if rec.Code != step.wantCode || !strings.Contains(rec.Body.String(), step.wantBody) {
			t.Errorf("%s: got %d %q, want %d containing %q", step.name, rec.Code, rec.Body.String(), step.wantCode, step.wantBody)
		}
		got, err := st.Playlist(ctx, anaID, playlist)
		if err != nil || got.Name != step.wantName {
			t.Errorf("%s: stored %+v, err %v; want name %q", step.name, got, err, step.wantName)
		}
	}
}

func TestDeletePlaylist(t *testing.T) {
	st := newStore(t)
	h := server.New(st)
	ana := register(h, "ana", "correct horse battery").Result().Cookies()
	bia := register(h, "bia", "correct horse battery").Result().Cookies()
	ctx := context.Background()
	anaID, _, err := st.PasswordHash(ctx, "ana")
	if err != nil {
		t.Fatal(err)
	}
	doomed, err := st.CreatePlaylist(ctx, anaID, "Rock")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreatePlaylist(ctx, anaID, "Samba"); err != nil {
		t.Fatal(err)
	}

	send := func(cookies []*http.Cookie, method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	path := fmt.Sprintf("/playlists/%d", doomed)

	if page := send(ana, http.MethodGet, path).Body.String(); !strings.Contains(page, `hx-delete="`+path+`"`) {
		t.Errorf("playlist page offers no way to delete it: %q", page)
	}
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"another user":    send(bia, http.MethodDelete, path),
		"id not a number": send(ana, http.MethodDelete, "/playlists/abc"),
	} {
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: got %d, want 404", name, rec.Code)
		}
	}
	if _, err := st.Playlist(ctx, anaID, doomed); err != nil {
		t.Fatalf("playlist after rejected deletes: %v", err)
	}

	rec := send(ana, http.MethodDelete, path)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || strings.Contains(body, "Rock") || !strings.Contains(body, "Samba") {
		t.Errorf("DELETE %s: got %d %q, want 200 with the list of what is left", path, rec.Code, body)
	}
}

func TestPlayPlaylistFromATrack(t *testing.T) {
	st := newStore(t)
	h := server.New(st)
	ana := register(h, "ana", "correct horse battery").Result().Cookies()
	bia := register(h, "bia", "correct horse battery").Result().Cookies()
	ctx := context.Background()
	anaID, _, err := st.PasswordHash(ctx, "ana")
	if err != nil {
		t.Fatal(err)
	}
	playlist, err := st.CreatePlaylist(ctx, anaID, "Rock")
	if err != nil {
		t.Fatal(err)
	}
	var songs []int64
	for _, title := range []string{"a", "b", "c"} {
		song, _, err := st.AddSong(ctx, store.Song{Title: title, Mime: "audio/mpeg"}, strings.NewReader(title), 1)
		if err != nil {
			t.Fatal(err)
		}
		songs = append(songs, song)
	}
	// Playlist order differs from catalog order: c, a, b.
	for _, i := range []int{2, 0, 1} {
		if err := st.AddToPlaylist(ctx, anaID, playlist, songs[i]); err != nil {
			t.Fatal(err)
		}
	}

	get := func(cookies []*http.Cookie, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	// "&" is written as "&amp;" in the HTML the server sends.
	player := fmt.Sprintf("/player?playlist=%d&position=", playlist)
	attr := strings.ReplaceAll(player, "&", "&amp;")

	page := get(ana, fmt.Sprintf("/playlists/%d", playlist)).Body.String()
	if !strings.Contains(page, `hx-get="`+attr+`0"`) || !strings.Contains(page, `hx-get="`+attr+`2"`) {
		t.Errorf("playlist page cannot start at each track: %q", page)
	}

	second := get(ana, player+"1")
	body := second.Body.String()
	if second.Code != http.StatusOK ||
		!strings.Contains(body, fmt.Sprintf(`src="/songs/%d/audio"`, songs[0])) ||
		!strings.Contains(body, `hx-get="`+attr+`2"`) || !strings.Contains(body, `hx-trigger="ended"`) {
		t.Errorf("GET %s1: got %d %q, want song %d and the next one on ended", player, second.Code, body, songs[0])
	}

	// No loop, and no request for a track that is not there.
	last := get(ana, player+"2")
	if last.Code != http.StatusOK || strings.Contains(last.Body.String(), "hx-get") {
		t.Errorf("GET %s2, the last track: got %d %q, want a player that asks for nothing more", player, last.Code, last.Body.String())
	}

	for name, rec := range map[string]*httptest.ResponseRecorder{
		"another user":             get(bia, player+"0"),
		"past the end":             get(ana, player+"3"),
		"negative position":        get(ana, player+"-1"),
		"position not a number":    get(ana, player+"abc"),
		"playlist id not a number": get(ana, "/player?playlist=abc&position=0"),
	} {
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: got %d, want 404", name, rec.Code)
		}
	}
}
