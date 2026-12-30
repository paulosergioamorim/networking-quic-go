package player_test

import (
	"context"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/player"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/servertest"
)

func TestPlaylistEndsAtItsLastTrack(t *testing.T) {
	ctx := context.Background()
	st := servertest.NewStore(t)
	catalog, mixes := servertest.Songs(st), servertest.Playlists(st)
	ids := servertest.AddNumberedSongs(t, st, 2)
	userID, err := servertest.Accounts(st).CreateUser(ctx, "ana", "hash")
	if err != nil {
		t.Fatal(err)
	}
	playlist, err := mixes.Create(ctx, userID, "mix")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range ids[1:] {
		if err := mixes.AddSong(ctx, userID, playlist, id); err != nil {
			t.Fatal(err)
		}
	}

	svc := player.NewService(catalog, mixes)
	for position, wantLast := range []bool{false, true} {
		song, last, err := svc.PlaylistTrack(ctx, userID, playlist, position)
		if err != nil {
			t.Fatal(err)
		}
		if want := ids[position+1]; song.ID != want || last != wantLast {
			t.Errorf("position %d: got song %d, last %t; want song %d, last %t", position, song.ID, last, want, wantLast)
		}
	}
}
