package playlists_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/server"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/servertest"
	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

func TestPlaylistTracksArePagedBy50(t *testing.T) {
	st := servertest.NewStore(t)
	h := servertest.WithSession(t, server.New(st))
	ids := servertest.AddNumberedSongs(t, st, 51)
	ctx := context.Background()
	tester, _, err := servertest.Accounts(st).PasswordHash(ctx, "tester")
	if err != nil {
		t.Fatal(err)
	}
	playlist, err := servertest.Playlists(st).Create(ctx, tester, "all")
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 51; i++ {
		if err := servertest.Playlists(st).AddSong(ctx, tester, playlist, ids[i]); err != nil {
			t.Fatal(err)
		}
	}
	path := fmt.Sprintf("/playlists/%d", playlist)

	got := servertest.Walk(t, h, path)
	if want := [][]string{servertest.SongTitles(1, 50), servertest.SongTitles(51, 51)}; !slices.EqualFunc(got, want, slices.Equal) {
		t.Fatalf("got pages %v, want %v", got, want)
	}

	// Moving the last loaded track down takes it to the next page, which then
	// has to come with the answer.
	body := servertest.Send(t, h, http.MethodPost, path+"/tracks/49/move", url.Values{"to": {"50"}, "shown": {"50"}})
	if n := len(servertest.ListedTitle.FindAllString(body, -1)); n != 51 {
		t.Fatalf("after moving down: got %d tracks, want 51", n)
	}
}

func TestCreateAndListOwnPlaylists(t *testing.T) {
	h := servertest.NewCheapSite(t)
	ana := servertest.Register(h, "ana", "correct horse battery").Result().Cookies()
	bia := servertest.Register(h, "bia", "correct horse battery").Result().Cookies()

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
}

func TestCreatePlaylistWithoutName(t *testing.T) {
	st := servertest.NewStore(t)
	h := server.New(st)
	session := servertest.Register(h, "ana", "correct horse battery").Result().Cookies()

	for _, name := range []string{"", "   "} {
		req := httptest.NewRequest(http.MethodPost, "/playlists", strings.NewReader(url.Values{"name": {name}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		for _, c := range session {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		body := rec.Body.String()
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(body, "Dê um nome à playlist.") {
			t.Fatalf("name %q: got %d %q, want 422 with the error", name, rec.Code, body)
		}
	}

	id, _, err := servertest.Accounts(st).PasswordHash(context.Background(), "ana")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := servertest.Playlists(st).List(context.Background(), id); err != nil || len(got) != 0 {
		t.Errorf("Playlists after rejected names: got %+v, err %v; want none", got, err)
	}
}

func TestPlaylistPageOnlyForItsOwner(t *testing.T) {
	st := servertest.NewStore(t)
	h := server.New(st)
	ana := servertest.Register(h, "ana", "correct horse battery").Result().Cookies()
	bia := servertest.Register(h, "bia", "correct horse battery").Result().Cookies()
	ctx := context.Background()
	anaID, _, err := servertest.Accounts(st).PasswordHash(ctx, "ana")
	if err != nil {
		t.Fatal(err)
	}
	playlist, err := servertest.Playlists(st).Create(ctx, anaID, "Rock de estrada")
	if err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"Primeira", "Segunda"} {
		song, _, err := servertest.Songs(st).Add(ctx, songs.Song{Title: title, Mime: "audio/mpeg"}, strings.NewReader(title), int64(len(title)))
		if err != nil {
			t.Fatal(err)
		}
		if err := servertest.Playlists(st).AddSong(ctx, anaID, playlist, song); err != nil {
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
	st := servertest.NewStore(t)
	h := server.New(st)
	ana := servertest.Register(h, "ana", "correct horse battery").Result().Cookies()
	bia := servertest.Register(h, "bia", "correct horse battery").Result().Cookies()
	ctx := context.Background()
	anaID, _, err := servertest.Accounts(st).PasswordHash(ctx, "ana")
	if err != nil {
		t.Fatal(err)
	}
	playlist, err := servertest.Playlists(st).Create(ctx, anaID, "Rock de estrada")
	if err != nil {
		t.Fatal(err)
	}
	song, _, err := servertest.Songs(st).Add(ctx, songs.Song{Title: "Primeira", Mime: "audio/mpeg"}, strings.NewReader("a"), 1)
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
	if !strings.Contains(catalog, "Rock de estrada") {
		t.Errorf("ana's catalog offers no way to add to the playlist: %q", catalog)
	}
	if others := send(bia, http.MethodGet, "/", nil).Body.String(); strings.Contains(others, "Rock de estrada") {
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

	songs, _, err := servertest.Playlists(st).Page(ctx, anaID, playlist, -1, 10)
	if err != nil || len(songs) != 1 || songs[0].ID != song {
		t.Errorf("PlaylistPage: got %+v, err %v; want the one added song", songs, err)
	}
}

func TestRemoveTrackFromPlaylistPage(t *testing.T) {
	st := servertest.NewStore(t)
	h := server.New(st)
	ana := servertest.Register(h, "ana", "correct horse battery").Result().Cookies()
	bia := servertest.Register(h, "bia", "correct horse battery").Result().Cookies()
	ctx := context.Background()
	anaID, _, err := servertest.Accounts(st).PasswordHash(ctx, "ana")
	if err != nil {
		t.Fatal(err)
	}
	playlist, err := servertest.Playlists(st).Create(ctx, anaID, "Rock de estrada")
	if err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"Primeira", "Segunda"} {
		song, _, err := servertest.Songs(st).Add(ctx, songs.Song{Title: title, Mime: "audio/mpeg"}, strings.NewReader(title), int64(len(title)))
		if err != nil {
			t.Fatal(err)
		}
		if err := servertest.Playlists(st).AddSong(ctx, anaID, playlist, song); err != nil {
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
	st := servertest.NewStore(t)
	h := server.New(st)
	ana := servertest.Register(h, "ana", "correct horse battery").Result().Cookies()
	bia := servertest.Register(h, "bia", "correct horse battery").Result().Cookies()
	ctx := context.Background()
	anaID, _, err := servertest.Accounts(st).PasswordHash(ctx, "ana")
	if err != nil {
		t.Fatal(err)
	}
	playlist, err := servertest.Playlists(st).Create(ctx, anaID, "Rock de estrada")
	if err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"a", "b", "c"} {
		song, _, err := servertest.Songs(st).Add(ctx, songs.Song{Title: title, Mime: "audio/mpeg"}, strings.NewReader(title), 1)
		if err != nil {
			t.Fatal(err)
		}
		if err := servertest.Playlists(st).AddSong(ctx, anaID, playlist, song); err != nil {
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
	if moved.Code != http.StatusOK || moved.Body.Len() == 0 {
		t.Errorf("POST %s: got %d %q, want 200 with the updated page", path, moved.Code, moved.Body.String())
	}
	if got := titles(t, st, anaID, playlist); got != "bca" {
		t.Errorf("playlist after moving 0 to 2: got %q, want %q", got, "bca")
	}
}

// titles concatenates the song titles of a playlist in playing order.
func titles(t *testing.T, st *store.Store, userID, playlistID int64) string {
	t.Helper()
	songs, _, err := servertest.Playlists(st).Page(context.Background(), userID, playlistID, -1, 10)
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
	st := servertest.NewStore(t)
	h := server.New(st)
	ana := servertest.Register(h, "ana", "correct horse battery").Result().Cookies()
	bia := servertest.Register(h, "bia", "correct horse battery").Result().Cookies()
	ctx := context.Background()
	anaID, _, err := servertest.Accounts(st).PasswordHash(ctx, "ana")
	if err != nil {
		t.Fatal(err)
	}
	playlist, err := servertest.Playlists(st).Create(ctx, anaID, "Rock")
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

	steps := []struct {
		name     string
		cookies  []*http.Cookie
		path     string
		newName  string
		wantCode int
		wantBody string
		wantName string
	}{
		{"owner", ana, path, "  Metal ", http.StatusOK, "Metal", "Metal"},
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
		got, err := servertest.Playlists(st).Get(ctx, anaID, playlist)
		if err != nil || got.Name != step.wantName {
			t.Errorf("%s: stored %+v, err %v; want name %q", step.name, got, err, step.wantName)
		}
	}
}

func TestDeletePlaylist(t *testing.T) {
	st := servertest.NewStore(t)
	h := server.New(st)
	ana := servertest.Register(h, "ana", "correct horse battery").Result().Cookies()
	bia := servertest.Register(h, "bia", "correct horse battery").Result().Cookies()
	ctx := context.Background()
	anaID, _, err := servertest.Accounts(st).PasswordHash(ctx, "ana")
	if err != nil {
		t.Fatal(err)
	}
	doomed, err := servertest.Playlists(st).Create(ctx, anaID, "Rock")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := servertest.Playlists(st).Create(ctx, anaID, "Samba"); err != nil {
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

	for name, rec := range map[string]*httptest.ResponseRecorder{
		"another user":    send(bia, http.MethodDelete, path),
		"id not a number": send(ana, http.MethodDelete, "/playlists/abc"),
	} {
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: got %d, want 404", name, rec.Code)
		}
	}
	if _, err := servertest.Playlists(st).Get(ctx, anaID, doomed); err != nil {
		t.Fatalf("playlist after rejected deletes: %v", err)
	}

	rec := send(ana, http.MethodDelete, path)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || strings.Contains(body, "Rock") || !strings.Contains(body, "Samba") {
		t.Errorf("DELETE %s: got %d %q, want 200 with the list of what is left", path, rec.Code, body)
	}
}
