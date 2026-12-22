package store_test

import (
	"context"
	"errors"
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
