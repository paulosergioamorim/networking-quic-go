package songs_test

import (
	"context"
	"errors"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/server/servertest"
	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
)

func TestListTellsWhetherMoreFollow(t *testing.T) {
	for _, tt := range []struct {
		name                string
		inCatalog, returned int
		more                bool
	}{
		{"exactly a page", 50, 50, false},
		{"one over a page", 51, 50, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			st := servertest.NewStore(t)
			servertest.AddNumberedSongs(t, st, tt.inCatalog)
			got, err := servertest.Songs(st).List(context.Background(), songs.ByTitle, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Songs) != tt.returned || got.More != tt.more || got.Total != tt.inCatalog {
				t.Fatalf("List: got %d songs, more %t, total %d; want %d, %t, %d",
					len(got.Songs), got.More, got.Total, tt.returned, tt.more, tt.inCatalog)
			}
		})
	}
}

func TestUpdate(t *testing.T) {
	text := func(s string) *string { return &s }
	for _, tt := range []struct {
		name          string
		title, artist *string
		want          songs.Song
		err           error
	}{
		{"only the title", text("new"), nil, songs.Song{Title: "new", Artist: "a"}, nil},
		{"only the artist", nil, text(""), songs.Song{Title: "t", Artist: ""}, nil},
		{"spaces around", text(" new "), text(" b "), songs.Song{Title: "new", Artist: "b"}, nil},
		{"blank title", text("  "), text("b"), songs.Song{Title: "t", Artist: "a"}, songs.ErrBlankTitle},
	} {
		t.Run(tt.name, func(t *testing.T) {
			st, id := servertest.StoreWithSong(t, []byte("audio"))
			svc := servertest.Songs(st)
			ctx := context.Background()
			if err := svc.Update(ctx, id, tt.title, tt.artist); !errors.Is(err, tt.err) {
				t.Fatalf("Update: got err %v, want %v", err, tt.err)
			}
			got, err := svc.Get(ctx, id)
			if err != nil || got.Title != tt.want.Title || got.Artist != tt.want.Artist {
				t.Fatalf("song afterwards: got %+v, err %v; want title %q, artist %q", got, err, tt.want.Title, tt.want.Artist)
			}
		})
	}
}
