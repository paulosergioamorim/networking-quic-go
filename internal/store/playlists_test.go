package store_test

import (
	"context"
	"errors"
	"slices"
	"strings"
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

func TestRenamePlaylistOnlyByItsOwner(t *testing.T) {
	st, ana := storeWithUser(t)
	ctx := context.Background()
	bia, err := st.CreateUser(ctx, "bia", "hash")
	if err != nil {
		t.Fatal(err)
	}
	id, err := st.CreatePlaylist(ctx, ana, "rock")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		userID   int64
		id       int64
		newName  string
		wantErr  error
		wantName string
	}{
		{"owner", ana, id, "metal", nil, "metal"},
		{"another user", bia, id, "samba", store.ErrNotFound, "metal"},
		{"unknown id", ana, id + 1, "samba", store.ErrNotFound, "metal"},
	}
	for _, tt := range tests {
		err := st.RenamePlaylist(ctx, tt.userID, tt.id, tt.newName)
		if !errors.Is(err, tt.wantErr) {
			t.Errorf("%s: got err %v, want %v", tt.name, err, tt.wantErr)
		}
		got, err := st.Playlists(ctx, ana)
		if err != nil {
			t.Fatal(err)
		}
		if want := []store.Playlist{{ID: id, Name: tt.wantName}}; !slices.Equal(got, want) {
			t.Errorf("%s: got %+v, want %+v", tt.name, got, want)
		}
	}
}

func TestAddToPlaylistAppends(t *testing.T) {
	st, ana := storeWithUser(t)
	ctx := context.Background()
	bia, err := st.CreateUser(ctx, "bia", "hash")
	if err != nil {
		t.Fatal(err)
	}
	playlist, err := st.CreatePlaylist(ctx, ana, "rock")
	if err != nil {
		t.Fatal(err)
	}
	addSong := func(title string) int64 {
		t.Helper()
		id, _, err := st.AddSong(ctx, store.Song{Title: title, Mime: "audio/mpeg"}, strings.NewReader(title), int64(len(title)))
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	first, second := addSong("first"), addSong("second")

	// The second song goes in first, so catalog order cannot pass for playlist order.
	for _, songID := range []int64{second, first, second} {
		if err := st.AddToPlaylist(ctx, ana, playlist, songID); err != nil {
			t.Fatal(err)
		}
	}
	rejected := []struct {
		name             string
		userID           int64
		playlist, songID int64
	}{
		{"another user", bia, playlist, first},
		{"unknown playlist", ana, playlist + 1, first},
		{"unknown song", ana, playlist, second + 1},
	}
	for _, tt := range rejected {
		err := st.AddToPlaylist(ctx, tt.userID, tt.playlist, tt.songID)
		if !errors.Is(err, store.ErrNotFound) {
			t.Errorf("%s: got err %v, want ErrNotFound", tt.name, err)
		}
	}

	songs, err := st.PlaylistSongs(ctx, ana, playlist)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, song := range songs {
		got = append(got, song.Title)
	}
	if want := []string{"second", "first", "second"}; !slices.Equal(got, want) {
		t.Errorf("PlaylistSongs: got %v, want %v", got, want)
	}
	if _, err := st.PlaylistSongs(ctx, bia, playlist); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("PlaylistSongs of another user: got err %v, want ErrNotFound", err)
	}
}

func TestDeletePlaylistRemovesItsSongs(t *testing.T) {
	st, ana := storeWithUser(t)
	ctx := context.Background()
	bia, err := st.CreateUser(ctx, "bia", "hash")
	if err != nil {
		t.Fatal(err)
	}
	playlist, err := st.CreatePlaylist(ctx, ana, "rock")
	if err != nil {
		t.Fatal(err)
	}
	song, _, err := st.AddSong(ctx, store.Song{Title: "first", Mime: "audio/mpeg"}, strings.NewReader("first"), 5)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddToPlaylist(ctx, ana, playlist, song); err != nil {
		t.Fatal(err)
	}

	if err := st.DeletePlaylist(ctx, bia, playlist); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("DeletePlaylist by another user: got err %v, want ErrNotFound", err)
	}
	if err := st.DeletePlaylist(ctx, ana, playlist); err != nil {
		t.Fatalf("DeletePlaylist by the owner: %v", err)
	}
	if _, err := st.PlaylistSongs(ctx, ana, playlist); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("PlaylistSongs of a deleted playlist: got err %v, want ErrNotFound", err)
	}

	// SQLite hands the freed id to the next playlist, which would inherit any track left behind.
	next, err := st.CreatePlaylist(ctx, ana, "jazz")
	if err != nil {
		t.Fatal(err)
	}
	songs, err := st.PlaylistSongs(ctx, ana, next)
	if err != nil || len(songs) != 0 {
		t.Errorf("PlaylistSongs of a new playlist: got %+v, err %v; want none", songs, err)
	}
}
