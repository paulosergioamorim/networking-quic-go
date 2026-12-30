package player_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/server"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/servertest"
	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
)

func TestAudioRange(t *testing.T) {
	data := []byte("ID3\x04fake mp3 bytes")
	st, id := servertest.StoreWithSong(t, data)

	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/songs/%d/audio", id), nil)
	req.Header.Set("Range", "bytes=4-7")
	rec := httptest.NewRecorder()
	servertest.WithSession(t, server.New(st)).ServeHTTP(rec, req)

	wantRange := fmt.Sprintf("bytes 4-7/%d", len(data))
	if rec.Code != http.StatusPartialContent ||
		rec.Header().Get("Content-Range") != wantRange ||
		!bytes.Equal(rec.Body.Bytes(), data[4:8]) {
		t.Fatalf("got %d %q %q, want 206 %q %q",
			rec.Code, rec.Header().Get("Content-Range"), rec.Body.Bytes(), wantRange, data[4:8])
	}
}

// The ETag lets a player resume or revalidate the audio it already has
// (RFC 9110, sections 13.1.2 and 13.1.5).
func TestAudioConditionalRequests(t *testing.T) {
	data := []byte("ID3\x04fake mp3 bytes")
	st, id := servertest.StoreWithSong(t, data)
	h := servertest.WithSession(t, server.New(st))
	get := func(header http.Header) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/songs/%d/audio", id), nil)
		req.Header = header
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	etag := get(http.Header{}).Header().Get("ETag")
	if !strings.HasPrefix(etag, `"`) {
		t.Fatalf("got ETag %q, want a strong one", etag)
	}

	tests := []struct {
		name   string
		header http.Header
		code   int
		body   []byte
	}{
		{"cached copy is current", http.Header{"If-None-Match": {etag}}, http.StatusNotModified, nil},
		{"resume of the same audio", http.Header{"Range": {"bytes=4-7"}, "If-Range": {etag}}, http.StatusPartialContent, data[4:8]},
		{"resume of other audio", http.Header{"Range": {"bytes=4-7"}, "If-Range": {`"other"`}}, http.StatusOK, data},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := get(tt.header)
			if rec.Code != tt.code || !bytes.Equal(rec.Body.Bytes(), tt.body) {
				t.Fatalf("got %d %q, want %d %q", rec.Code, rec.Body.Bytes(), tt.code, tt.body)
			}
		})
	}
}

func TestAudioNotFound(t *testing.T) {
	st, id := servertest.StoreWithSong(t, []byte("ID3\x04fake mp3 bytes"))
	h := servertest.WithSession(t, server.New(st))

	tests := []struct {
		name string
		path string
	}{
		{"unknown id", fmt.Sprintf("/songs/%d/audio", id+1)},
		{"non-numeric id", "/songs/abc/audio"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))
			if rec.Code != http.StatusNotFound {
				t.Fatalf("GET %s: got %d, want 404", tt.path, rec.Code)
			}
		})
	}
}

func TestPlayerFollowsTheCatalogOrder(t *testing.T) {
	st := servertest.NewStore(t)
	h := servertest.WithSession(t, server.New(st))
	ids := servertest.AddNumberedSongs(t, st, 3)

	for _, tt := range []struct {
		name, sort string
		song, next int
	}{
		{"by title", "title", 1, 2},
		{"by artist", "artist", 2, 1},
		{"last wraps to the first", "title", 3, 1},
	} {
		body := servertest.Send(t, h, http.MethodGet, fmt.Sprintf("/player?song=%d&sort=%s", ids[tt.song], tt.sort), nil)
		want := fmt.Sprintf(`hx-get="/player?song=%d&amp;sort=%s"`, ids[tt.next], tt.sort)
		if !strings.Contains(body, want) {
			t.Errorf("%s: player lacks %s:\n%s", tt.name, want, body)
		}
	}
}

func TestPlayerFragment(t *testing.T) {
	st, id := servertest.StoreWithSong(t, []byte("ID3\x04fake mp3 bytes"))
	h := servertest.WithSession(t, server.New(st))

	tests := []struct {
		name     string
		path     string
		wantCode int
		wantBody string
	}{
		{"known song", fmt.Sprintf("/player?song=%d", id), http.StatusOK,
			fmt.Sprintf(`src="/songs/%d/audio"`, id)},
		{"unknown song", fmt.Sprintf("/player?song=%d", id+1), http.StatusNotFound, ""},
		{"non-numeric id", "/player?song=abc", http.StatusNotFound, ""},
		{"nothing to play", "/player", http.StatusNotFound, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))
			if rec.Code != tt.wantCode || !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Fatalf("GET %s: got %d %q, want %d containing %q", tt.path, rec.Code, rec.Body.String(), tt.wantCode, tt.wantBody)
			}
		})
	}
}

func TestPlayPlaylistFromATrack(t *testing.T) {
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
	var added []int64
	for _, title := range []string{"a", "b", "c"} {
		song, _, err := servertest.Songs(st).Add(ctx, songs.Song{Title: title, Mime: "audio/mpeg"}, strings.NewReader(title), 1)
		if err != nil {
			t.Fatal(err)
		}
		added = append(added, song)
	}
	// Playlist order differs from catalog order: c, a, b.
	for _, i := range []int{2, 0, 1} {
		if err := servertest.Playlists(st).AddSong(ctx, anaID, playlist, added[i]); err != nil {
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
	player := fmt.Sprintf("/player?playlist=%d&position=", playlist)

	second := get(ana, player+"1")
	body := second.Body.String()
	if second.Code != http.StatusOK ||
		!strings.Contains(body, fmt.Sprintf(`src="/songs/%d/audio"`, added[0])) {
		t.Errorf("GET %s1: got %d %q, want song %d", player, second.Code, body, added[0])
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
