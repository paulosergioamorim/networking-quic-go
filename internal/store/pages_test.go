package store_test

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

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

func TestPlaylistPageStartsAfterAPosition(t *testing.T) {
	st, ana := storeWithUser(t)
	ctx := context.Background()
	playlist, err := st.CreatePlaylist(ctx, ana, "p")
	if err != nil {
		t.Fatal(err)
	}
	for _, title := range "cab" {
		id, _, err := st.AddSong(ctx, store.Song{Title: string(title), Mime: "audio/mpeg"}, strings.NewReader(string(title)), 1)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.AddToPlaylist(ctx, ana, playlist, id); err != nil {
			t.Fatal(err)
		}
	}

	page, total, err := st.PlaylistPage(ctx, ana, playlist, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 1 || page[0].Title != "a" || total != 3 {
		t.Fatalf("got %+v of %d, want only a of 3", page, total)
	}
	if _, _, err := st.PlaylistPage(ctx, ana+1, playlist, -1, 1); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("page of someone else's playlist: got err %v, want ErrNotFound", err)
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
