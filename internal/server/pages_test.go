package server_test

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/server"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

// addNumberedSongs adds n songs titled "Song 01", "Song 02"… in reverse, whose
// artists sort the opposite way, and returns their ids by number.
func addNumberedSongs(t *testing.T, st *store.Store, n int) []int64 {
	t.Helper()
	ids := make([]int64, n+1)
	for i := n; i > 0; i-- {
		id, _, err := st.AddSong(context.Background(),
			store.Song{Title: fmt.Sprintf("Song %02d", i), Artist: fmt.Sprintf("Artist %02d", n-i), Mime: "audio/mpeg"},
			strings.NewReader(fmt.Sprintf("%02d", i)), 2)
		if err != nil {
			t.Fatal(err)
		}
		ids[i] = id
	}
	return ids
}

var (
	listedTitle = regexp.MustCompile(`aria-label="Tocar (Song \d+)"`)
	nextPage    = regexp.MustCompile(`hx-get="(/(?:songs|playlists/\d+/tracks)\?[^"]*(?:id|after)=[^"]*)"`)
)

func send(t *testing.T, h http.Handler, method, path string, form url.Values) string {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s %s: got %d %q, want 200", method, path, rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

// walk follows the "load more" links from path and returns the titles of each page.
func walk(t *testing.T, h http.Handler, path string) (pages [][]string) {
	t.Helper()
	for path != "" && len(pages) < 5 {
		body := send(t, h, http.MethodGet, path, nil)
		var titles []string
		for _, m := range listedTitle.FindAllStringSubmatch(body, -1) {
			titles = append(titles, m[1])
		}
		pages = append(pages, titles)
		path = ""
		if m := nextPage.FindStringSubmatch(body); m != nil {
			path = html.UnescapeString(m[1])
		}
	}
	return pages
}

func songTitles(from, to int) []string {
	var want []string
	step := 1
	if to < from {
		step = -1
	}
	for i := from; i != to+step; i += step {
		want = append(want, fmt.Sprintf("Song %02d", i))
	}
	return want
}

func TestCatalogIsPagedBy50(t *testing.T) {
	st := newStore(t)
	h := withSession(t, server.New(st))
	addNumberedSongs(t, st, 51)

	tests := []struct {
		name, path string
		want       [][]string
	}{
		{"by title by default", "/", [][]string{songTitles(1, 50), songTitles(51, 51)}},
		{"by artist", "/?sort=artist", [][]string{songTitles(51, 2), songTitles(1, 1)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := walk(t, h, tt.path)
			if !slices.EqualFunc(got, tt.want, slices.Equal) {
				t.Fatalf("got pages %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPlayerFollowsTheCatalogOrder(t *testing.T) {
	st := newStore(t)
	h := withSession(t, server.New(st))
	ids := addNumberedSongs(t, st, 3)

	for _, tt := range []struct {
		name, sort string
		song, next int
	}{
		{"by title", "title", 1, 2},
		{"by artist", "artist", 2, 1},
		{"last wraps to the first", "title", 3, 1},
	} {
		body := send(t, h, http.MethodGet, fmt.Sprintf("/player?song=%d&sort=%s", ids[tt.song], tt.sort), nil)
		want := fmt.Sprintf(`hx-get="/player?song=%d&amp;sort=%s"`, ids[tt.next], tt.sort)
		if !strings.Contains(body, want) {
			t.Errorf("%s: player lacks %s:\n%s", tt.name, want, body)
		}
	}
}

func TestPlaylistTracksArePagedBy50(t *testing.T) {
	st := newStore(t)
	h := withSession(t, server.New(st))
	ids := addNumberedSongs(t, st, 51)
	ctx := context.Background()
	tester, _, err := st.PasswordHash(ctx, "tester")
	if err != nil {
		t.Fatal(err)
	}
	playlist, err := st.CreatePlaylist(ctx, tester, "all")
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 51; i++ {
		if err := st.AddToPlaylist(ctx, tester, playlist, ids[i]); err != nil {
			t.Fatal(err)
		}
	}
	path := fmt.Sprintf("/playlists/%d", playlist)

	got := walk(t, h, path)
	if want := [][]string{songTitles(1, 50), songTitles(51, 51)}; !slices.EqualFunc(got, want, slices.Equal) {
		t.Fatalf("got pages %v, want %v", got, want)
	}

	// Moving the last loaded track down takes it to the next page, which then
	// has to come with the answer.
	body := send(t, h, http.MethodPost, path+"/tracks/49/move", url.Values{"to": {"50"}, "shown": {"50"}})
	if n := len(listedTitle.FindAllString(body, -1)); n != 51 {
		t.Fatalf("after moving down: got %d tracks, want 51", n)
	}
}

// confirm.js shows the question of hx-confirm in this dialog instead of the one
// of the browser. It is outside #content, so it survives the swaps.
func TestPagesHaveAConfirmationDialog(t *testing.T) {
	h := withSession(t, server.New(newStore(t)))
	for _, path := range []string{"/", "/playlists", "/uploads"} {
		body := send(t, h, http.MethodGet, path, nil)
		for _, want := range []string{`<dialog id="confirm"`, `<script src="/static/confirm.js"`} {
			if !strings.Contains(body, want) {
				t.Errorf("%s lacks %s", path, want)
			}
		}
	}
}
