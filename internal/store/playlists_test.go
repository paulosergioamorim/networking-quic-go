package store_test

import (
	"context"
	"slices"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

func TestPlaylistsListsOnlyTheOwners(t *testing.T) {
	st, ana := storeWithUser(t)
	ctx := context.Background()
	bia, err := st.CreateUser(ctx, "bia", "hash")
	if err != nil {
		t.Fatal(err)
	}

	create := func(userID int64, name string) store.Playlist {
		t.Helper()
		id, err := st.CreatePlaylist(ctx, userID, name)
		if err != nil {
			t.Fatal(err)
		}
		return store.Playlist{ID: id, Name: name}
	}
	rock := create(ana, "rock")
	create(bia, "samba")
	jazz := create(ana, "jazz")

	got, err := st.Playlists(ctx, ana)
	if err != nil {
		t.Fatal(err)
	}
	if want := []store.Playlist{rock, jazz}; !slices.Equal(got, want) {
		t.Fatalf("Playlists: got %+v, want %+v", got, want)
	}
}
