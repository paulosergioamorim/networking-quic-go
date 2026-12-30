package songs_test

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

	"github.com/paulosergioamorim/networking-quic-go/internal/apperr"
	"github.com/paulosergioamorim/networking-quic-go/internal/database"
	"github.com/paulosergioamorim/networking-quic-go/internal/playlists"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/servertest"
	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

// storeWithUser returns a fresh store holding one user, and that user's id.
func storeWithUser(t *testing.T) (*store.Store, int64) {
	t.Helper()
	st := servertest.NewStore(t)
	id, err := servertest.Accounts(st).CreateUser(context.Background(), "ana", "hash")
	if err != nil {
		t.Fatal(err)
	}
	return st, id
}

func TestDuplicateDoesNotCountAgainstQuota(t *testing.T) {
	st, userID := storeWithUser(t)
	svc := servertest.Songs(st)
	ctx := context.Background()
	const audio = "some audio"
	song := songs.Song{Title: "t", Mime: "audio/mpeg", UploadedBy: userID}
	add := func() (int64, bool, error) {
		return svc.Add(ctx, song, strings.NewReader(audio), int64(len(audio)), songs.WithinQuota(int64(len(audio))))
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
	svc := servertest.Songs(st)
	ctx := context.Background()
	const uploads = 8
	const size = int64(len("audio 0"))

	start := make(chan struct{})
	errs := make(chan error, uploads)
	for i := range uploads {
		go func() {
			<-start
			song := songs.Song{Title: "t", Mime: "audio/mpeg", UploadedBy: userID}
			audio := fmt.Sprintf("audio %d", i)
			_, _, err := svc.Add(ctx, song, slowReader{strings.NewReader(audio)}, size, songs.WithinQuota(size))
			errs <- err
		}()
	}
	close(start)

	var added, rejected int
	for range uploads {
		switch err := <-errs; {
		case err == nil:
			added++
		case errors.Is(err, songs.ErrQuotaExceeded):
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
	svc := servertest.Songs(st)
	ctx := context.Background()
	// Ties in title, in artist and in both, and mixed case.
	for i, s := range []struct{ title, artist string }{
		{"beta", "Zed"}, {"Alpha", "yan"}, {"alpha", "Xiu"}, {"gamma", "yan"}, {"gamma", "yan"}, {"delta", ""},
	} {
		_, _, err := svc.Add(ctx, songs.Song{Title: s.title, Artist: s.artist, Mime: "audio/mpeg"}, strings.NewReader(strconv.Itoa(i)), 1)
		if err != nil {
			t.Fatal(err)
		}
	}

	tests := []struct {
		name string
		sort songs.Sort
		want string // ids, in order
	}{
		{"by title, then insertion", songs.ByTitle, "2 3 1 6 4 5"},
		{"by artist, then title", songs.ByArtist, "6 3 2 4 5 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			var after *songs.Song
			for {
				page, err := svc.Page(ctx, tt.sort, after, 2)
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

func TestAddSongDedupesByContent(t *testing.T) {
	st := servertest.NewStore(t)
	svc := servertest.Songs(st)
	ctx := context.Background()
	data := "ID3\x04fake mp3 bytes"

	first, added, err := svc.Add(ctx, songs.Song{Title: "first", Mime: "audio/mpeg"},
		strings.NewReader(data), int64(len(data)))
	if err != nil || !added {
		t.Fatalf("first AddSong: got added %v, err %v; want added", added, err)
	}
	again, added, err := svc.Add(ctx, songs.Song{Title: "again", Mime: "audio/mpeg"},
		strings.NewReader(data), int64(len(data)))
	if err != nil || added || again != first {
		t.Fatalf("AddSong with the same audio: got id %d, added %v, err %v; want id %d, not added",
			again, added, err, first)
	}

	songs, err := svc.Page(ctx, songs.ByTitle, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(songs) != 1 || songs[0].Title != "first" {
		t.Fatalf("got songs %+v, want only first", songs)
	}
}

func TestAddSongShortData(t *testing.T) {
	st := servertest.NewStore(t)
	svc := servertest.Songs(st)
	ctx := context.Background()

	data := "only 10 b."
	_, _, err := svc.Add(ctx, songs.Song{Title: "t", Artist: "a", Mime: "audio/mpeg"},
		strings.NewReader(data), int64(len(data))+5)
	if err == nil {
		t.Fatal("AddSong with fewer bytes than size: got nil error")
	}

	// A fresh database hands out rowid 1 first, so a committed song would live there.
	err = svc.WithAudio(ctx, 1, func(string, []byte, io.ReadSeeker) error { return nil })
	if !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("song 1 after failed AddSong: got err %v, want ErrNotFound", err)
	}
}

func TestDeleteSongOnlyByItsUploader(t *testing.T) {
	st, ana := storeWithUser(t)
	svc := servertest.Songs(st)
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
			id, _, err := svc.Add(ctx, songs.Song{Title: tt.name, Mime: "audio/mpeg", UploadedBy: tt.uploadedBy}, strings.NewReader(tt.audio), 1)
			if err != nil {
				t.Fatal(err)
			}

			err = svc.Delete(ctx, id, songs.UploadedBy(ana))
			if tt.deleted != (err == nil) || !tt.deleted && !errors.Is(err, apperr.ErrNotFound) {
				t.Fatalf("DeleteSong: got err %v, want deleted %t", err, tt.deleted)
			}
			if _, err := svc.Get(ctx, id); errors.Is(err, apperr.ErrNotFound) != tt.deleted {
				t.Fatalf("Song afterwards: got err %v, want deleted %t", err, tt.deleted)
			}
		})
	}
}

func TestReopenKeepsSongs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	ctx := context.Background()
	want := "ID3\x04fake mp3 bytes"

	db, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	id, _, err := songs.NewService(db, playlists.ForgetSong).Add(ctx, songs.Song{Title: "t", Artist: "a", Mime: "audio/mpeg"},
		strings.NewReader(want), int64(len(want)))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	db, err = database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	var got []byte
	err = songs.NewService(db, playlists.ForgetSong).WithAudio(ctx, id, func(_ string, _ []byte, audio io.ReadSeeker) error {
		got, err = io.ReadAll(audio)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatalf("audio after reopen: got %q, want %q", got, want)
	}
}
