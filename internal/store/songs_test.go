package store_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/server/servertest"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

func TestDuplicateDoesNotCountAgainstQuota(t *testing.T) {
	st, userID := storeWithUser(t)
	ctx := context.Background()
	const audio = "some audio"
	song := store.Song{Title: "t", Mime: "audio/mpeg", UploadedBy: userID}
	add := func() (int64, bool, error) {
		return st.AddSong(ctx, song, strings.NewReader(audio), int64(len(audio)), store.WithinQuota(int64(len(audio))))
	}

	first, _, err := add()
	if err != nil {
		t.Fatal(err)
	}
	again, added, err := add()

	if err != nil || added || again != first {
		t.Fatalf("re-add with the quota full: got id %d added %t err %v, want id %d, false, nil", again, added, err, first)
	}
}

func TestConcurrentUploadsStayWithinQuota(t *testing.T) {
	st, userID := storeWithUser(t)
	ctx := context.Background()
	const uploads = 8
	const size = int64(len("audio 0"))

	start := make(chan struct{})
	errs := make(chan error, uploads)
	for i := range uploads {
		go func() {
			<-start
			song := store.Song{Title: "t", Mime: "audio/mpeg", UploadedBy: userID}
			audio := fmt.Sprintf("audio %d", i)
			_, _, err := st.AddSong(ctx, song, slowReader{strings.NewReader(audio)}, size, store.WithinQuota(size))
			errs <- err
		}()
	}
	close(start)

	var added, rejected int
	for range uploads {
		switch err := <-errs; {
		case err == nil:
			added++
		case errors.Is(err, store.ErrQuotaExceeded):
			rejected++
		default:
			t.Fatal(err)
		}
	}
	if added != 1 || rejected != uploads-1 {
		t.Fatalf("with room for one of %d uploads: %d added and %d rejected", uploads, added, rejected)
	}
}

// slowReader keeps an upload in progress long enough for the others to overlap it.
type slowReader struct{ r io.Reader }

func (s slowReader) Read(p []byte) (int, error) {
	time.Sleep(20 * time.Millisecond)
	return s.r.Read(p)
}

func TestSongsPageWalksTheCatalogInOrder(t *testing.T) {
	st, _ := storeWithUser(t)
	ctx := context.Background()
	// Ties in title, in artist and in both, and mixed case.
	for i, s := range []struct{ title, artist string }{
		{"beta", "Zed"}, {"Alpha", "yan"}, {"alpha", "Xiu"}, {"gamma", "yan"}, {"gamma", "yan"}, {"delta", ""},
	} {
		_, _, err := st.AddSong(ctx, store.Song{Title: s.title, Artist: s.artist, Mime: "audio/mpeg"}, strings.NewReader(strconv.Itoa(i)), 1)
		if err != nil {
			t.Fatal(err)
		}
	}

	tests := []struct {
		name string
		sort store.Sort
		want string // ids, in order
	}{
		{"by title, then insertion", store.ByTitle, "2 3 1 6 4 5"},
		{"by artist, then title", store.ByArtist, "6 3 2 4 5 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			var after *store.Song
			for {
				page, err := st.SongsPage(ctx, tt.sort, after, 2)
				if err != nil {
					t.Fatal(err)
				}
				if len(page) == 0 || len(got) > 6 {
					break
				}
				for _, song := range page {
					got = append(got, strconv.FormatInt(song.ID, 10))
				}
				after = &page[len(page)-1]
			}
			if strings.Join(got, " ") != tt.want {
				t.Fatalf("got %v, want %s", got, tt.want)
			}
		})
	}
}

func TestParseSortFallsBackToTitle(t *testing.T) {
	tests := []struct {
		name string
		want store.Sort
	}{
		{"title", store.ByTitle},
		{"artist", store.ByArtist},
		{"", store.ByTitle},
		{"duration", store.ByTitle},
	}
	for _, tt := range tests {
		if got := store.ParseSort(tt.name); got != tt.want {
			t.Errorf("ParseSort(%q): got %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestAddSongDedupesByContent(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ctx := context.Background()
	data := "ID3\x04fake mp3 bytes"

	first, added, err := st.AddSong(ctx, store.Song{Title: "first", Mime: "audio/mpeg"},
		strings.NewReader(data), int64(len(data)))
	if err != nil || !added {
		t.Fatalf("first AddSong: got added %v, err %v; want added", added, err)
	}
	again, added, err := st.AddSong(ctx, store.Song{Title: "again", Mime: "audio/mpeg"},
		strings.NewReader(data), int64(len(data)))
	if err != nil || added || again != first {
		t.Fatalf("AddSong with the same audio: got id %d, added %v, err %v; want id %d, not added",
			again, added, err, first)
	}

	songs, err := st.SongsPage(ctx, store.ByTitle, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(songs) != 1 || songs[0].Title != "first" {
		t.Fatalf("got songs %+v, want only first", songs)
	}
}

func TestAddSongShortData(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ctx := context.Background()

	data := "only 10 b."
	_, _, err = st.AddSong(ctx, store.Song{Title: "t", Artist: "a", Mime: "audio/mpeg"},
		strings.NewReader(data), int64(len(data))+5)
	if err == nil {
		t.Fatal("AddSong with fewer bytes than size: got nil error")
	}

	// A fresh database hands out rowid 1 first, so a committed song would live there.
	err = st.WithAudio(ctx, 1, func(string, []byte, io.ReadSeeker) error { return nil })
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("song 1 after failed AddSong: got err %v, want ErrNotFound", err)
	}
}

func TestDeleteSongRemovesItFromPlaylists(t *testing.T) {
	st, ana := storeWithUser(t)
	ctx := context.Background()
	bia, err := servertest.Accounts(st).CreateUser(ctx, "bia", "hash")
	if err != nil {
		t.Fatal(err)
	}
	songs := map[rune]int64{}
	for _, title := range "abc" {
		id, _, err := st.AddSong(ctx, store.Song{Title: string(title), Mime: "audio/mpeg"}, strings.NewReader(string(title)), 1)
		if err != nil {
			t.Fatal(err)
		}
		songs[title] = id
	}
	playlistOf := func(userID int64, titles string) int64 {
		t.Helper()
		id, err := st.CreatePlaylist(ctx, userID, titles)
		if err != nil {
			t.Fatal(err)
		}
		for _, title := range titles {
			if err := st.AddToPlaylist(ctx, userID, id, songs[title]); err != nil {
				t.Fatal(err)
			}
		}
		return id
	}
	// Repeated, adjacent and last, so closing one gap moves another occurrence.
	anas := playlistOf(ana, "abbcb")
	bias := playlistOf(bia, "cbc")

	if err := st.DeleteSong(ctx, songs['b']); err != nil {
		t.Fatal(err)
	}
	if got := playlistTitles(t, st, ana, anas); got != "ac" {
		t.Errorf("ana's playlist: got %q, want %q", got, "ac")
	}
	if got := playlistTitles(t, st, bia, bias); got != "cc" {
		t.Errorf("bia's playlist: got %q, want %q", got, "cc")
	}
	// Listing hides gaps; addressing the second track by position does not.
	if err := st.RemoveFromPlaylist(ctx, ana, anas, 1); err != nil {
		t.Errorf("remove position 1 after DeleteSong: %v", err)
	}
	if _, err := st.Song(ctx, songs['b']); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("Song of a deleted song: got err %v, want ErrNotFound", err)
	}
	if err := st.DeleteSong(ctx, songs['b']); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("DeleteSong twice: got err %v, want ErrNotFound", err)
	}
}

func TestDeleteSongOnlyByItsUploader(t *testing.T) {
	st, ana := storeWithUser(t)
	ctx := context.Background()
	bia, err := servertest.Accounts(st).CreateUser(ctx, "bia", "hash")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		uploadedBy int64
		audio      string
		deleted    bool
	}{
		{"own song", ana, "a", true},
		{"song of another user", bia, "b", false},
		{"imported song", 0, "c", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, _, err := st.AddSong(ctx, store.Song{Title: tt.name, Mime: "audio/mpeg", UploadedBy: tt.uploadedBy}, strings.NewReader(tt.audio), 1)
			if err != nil {
				t.Fatal(err)
			}

			err = st.DeleteSong(ctx, id, store.UploadedBy(ana))
			if tt.deleted != (err == nil) || !tt.deleted && !errors.Is(err, store.ErrNotFound) {
				t.Fatalf("DeleteSong: got err %v, want deleted %t", err, tt.deleted)
			}
			if _, err := st.Song(ctx, id); errors.Is(err, store.ErrNotFound) != tt.deleted {
				t.Fatalf("Song afterwards: got err %v, want deleted %t", err, tt.deleted)
			}
		})
	}
}
