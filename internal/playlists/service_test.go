package playlists_test

import (
	"context"
	"errors"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/playlists"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/servertest"
)

func TestNameIsRequired(t *testing.T) {
	for _, tt := range []struct {
		name, given, stored string
		err                 error
	}{
		{"spaces around", " metal ", "metal", nil},
		{"empty", "", "", playlists.ErrUnnamed},
		{"only spaces", "  ", "", playlists.ErrUnnamed},
	} {
		t.Run(tt.name, func(t *testing.T) {
			st, ana := storeWithUser(t)
			svc := servertest.Playlists(st)
			ctx := context.Background()
			kept, err := svc.Create(ctx, ana, "rock")
			if err != nil {
				t.Fatal(err)
			}

			created, err := svc.Create(ctx, ana, tt.given)
			if !errors.Is(err, tt.err) {
				t.Errorf("Create: got err %v, want %v", err, tt.err)
			}
			if err := svc.Rename(ctx, ana, kept, tt.given); !errors.Is(err, tt.err) {
				t.Errorf("Rename: got err %v, want %v", err, tt.err)
			}
			if tt.err != nil {
				if got, err := svc.List(ctx, ana); err != nil || len(got) != 1 || got[0].Name != "rock" {
					t.Errorf("playlists afterwards: got %+v, err %v; want only rock", got, err)
				}
				return
			}
			for _, id := range []int64{created, kept} {
				if got, err := svc.Get(ctx, ana, id); err != nil || got.Name != tt.stored {
					t.Errorf("playlist %d: got %+v, err %v; want name %q", id, got, err, tt.stored)
				}
			}
		})
	}
}

func TestTracksTellsWhetherMoreFollow(t *testing.T) {
	st, ana := storeWithUser(t)
	svc := servertest.Playlists(st)
	ctx := context.Background()
	playlist, err := svc.Create(ctx, ana, "rock")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range servertest.AddNumberedSongs(t, st, 3)[1:] {
		if err := svc.AddSong(ctx, ana, playlist, id); err != nil {
			t.Fatal(err)
		}
	}
	for _, tt := range []struct {
		name            string
		after, limit    int
		first, returned int
		more            bool
	}{
		{"start", -1, 2, 0, 2, true},
		{"up to the last", 0, 2, 1, 2, false},
		{"room to spare", 1, 2, 2, 1, false},
		{"past the end", 2, 2, 0, 0, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := svc.Tracks(ctx, ana, playlist, tt.after, tt.limit)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Tracks) != tt.returned || got.More != tt.more || got.Total != 3 {
				t.Fatalf("Tracks: got %+v; want %d of 3, more %t", got, tt.returned, tt.more)
			}
			if tt.returned > 0 && got.Tracks[0].Position != tt.first {
				t.Fatalf("first position: got %d, want %d", got.Tracks[0].Position, tt.first)
			}
		})
	}
}
