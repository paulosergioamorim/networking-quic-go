package playlists_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/apperr"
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

func TestPlaylistsListsOnlyTheOwners(t *testing.T) {
	st, ana := storeWithUser(t)
	ctx := context.Background()
	bia, err := servertest.Accounts(st).CreateUser(ctx, "bia", "hash")
	if err != nil {
		t.Fatal(err)
	}

	create := func(userID int64, name string) playlists.Playlist {
		t.Helper()
		id, err := servertest.Playlists(st).Create(ctx, userID, name)
		if err != nil {
			t.Fatal(err)
		}
		return playlists.Playlist{ID: id, Name: name}
	}
	rock := create(ana, "rock")
	create(bia, "samba")
	jazz := create(ana, "jazz")

	got, err := servertest.Playlists(st).List(ctx, ana)
	if err != nil {
		t.Fatal(err)
	}
	if want := []playlists.Playlist{rock, jazz}; !slices.Equal(got, want) {
		t.Fatalf("Playlists: got %+v, want %+v", got, want)
	}
}

func TestRenamePlaylistOnlyByItsOwner(t *testing.T) {
	st, ana := storeWithUser(t)
	ctx := context.Background()
	bia, err := servertest.Accounts(st).CreateUser(ctx, "bia", "hash")
	if err != nil {
		t.Fatal(err)
	}
	id, err := servertest.Playlists(st).Create(ctx, ana, "rock")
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
		{"another user", bia, id, "samba", apperr.ErrNotFound, "metal"},
		{"unknown id", ana, id + 1, "samba", apperr.ErrNotFound, "metal"},
	}
	for _, tt := range tests {
		err := servertest.Playlists(st).Rename(ctx, tt.userID, tt.id, tt.newName)
		if !errors.Is(err, tt.wantErr) {
			t.Errorf("%s: got err %v, want %v", tt.name, err, tt.wantErr)
		}
		got, err := servertest.Playlists(st).List(ctx, ana)
		if err != nil {
			t.Fatal(err)
		}
		if want := []playlists.Playlist{{ID: id, Name: tt.wantName}}; !slices.Equal(got, want) {
			t.Errorf("%s: got %+v, want %+v", tt.name, got, want)
		}
	}
}

func TestAddToPlaylistAppends(t *testing.T) {
	st, ana := storeWithUser(t)
	ctx := context.Background()
	bia, err := servertest.Accounts(st).CreateUser(ctx, "bia", "hash")
	if err != nil {
		t.Fatal(err)
	}
	playlist, err := servertest.Playlists(st).Create(ctx, ana, "rock")
	if err != nil {
		t.Fatal(err)
	}
	addSong := func(title string) int64 {
		t.Helper()
		id, _, err := servertest.Songs(st).Add(ctx, songs.Song{Title: title, Mime: "audio/mpeg"}, strings.NewReader(title), int64(len(title)))
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	first, second := addSong("first"), addSong("second")

	// The second song goes in first, so catalog order cannot pass for playlist order.
	for _, songID := range []int64{second, first, second} {
		if err := servertest.Playlists(st).AddSong(ctx, ana, playlist, songID); err != nil {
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
		err := servertest.Playlists(st).AddSong(ctx, tt.userID, tt.playlist, tt.songID)
		if !errors.Is(err, apperr.ErrNotFound) {
			t.Errorf("%s: got err %v, want ErrNotFound", tt.name, err)
		}
	}

	songs, _, err := servertest.Playlists(st).Page(ctx, ana, playlist, -1, 10)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, song := range songs {
		got = append(got, song.Title)
	}
	if want := []string{"second", "first", "second"}; !slices.Equal(got, want) {
		t.Errorf("PlaylistPage: got %v, want %v", got, want)
	}
	if _, _, err := servertest.Playlists(st).Page(ctx, bia, playlist, -1, 10); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("PlaylistPage of another user: got err %v, want ErrNotFound", err)
	}
}

func TestDeletePlaylistRemovesItsSongs(t *testing.T) {
	st, ana := storeWithUser(t)
	ctx := context.Background()
	bia, err := servertest.Accounts(st).CreateUser(ctx, "bia", "hash")
	if err != nil {
		t.Fatal(err)
	}
	playlist, err := servertest.Playlists(st).Create(ctx, ana, "rock")
	if err != nil {
		t.Fatal(err)
	}
	song, _, err := servertest.Songs(st).Add(ctx, songs.Song{Title: "first", Mime: "audio/mpeg"}, strings.NewReader("first"), 5)
	if err != nil {
		t.Fatal(err)
	}
	if err := servertest.Playlists(st).AddSong(ctx, ana, playlist, song); err != nil {
		t.Fatal(err)
	}

	if err := servertest.Playlists(st).Delete(ctx, bia, playlist); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("DeletePlaylist by another user: got err %v, want ErrNotFound", err)
	}
	if err := servertest.Playlists(st).Delete(ctx, ana, playlist); err != nil {
		t.Fatalf("DeletePlaylist by the owner: %v", err)
	}
	if _, _, err := servertest.Playlists(st).Page(ctx, ana, playlist, -1, 10); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("PlaylistPage of a deleted playlist: got err %v, want ErrNotFound", err)
	}

	// SQLite hands the freed id to the next playlist, which would inherit any track left behind.
	next, err := servertest.Playlists(st).Create(ctx, ana, "jazz")
	if err != nil {
		t.Fatal(err)
	}
	songs, _, err := servertest.Playlists(st).Page(ctx, ana, next, -1, 10)
	if err != nil || len(songs) != 0 {
		t.Errorf("PlaylistPage of a new playlist: got %+v, err %v; want none", songs, err)
	}
}

func TestRemoveFromPlaylistClosesTheGap(t *testing.T) {
	st, ana := storeWithUser(t)
	ctx := context.Background()
	bia, err := servertest.Accounts(st).CreateUser(ctx, "bia", "hash")
	if err != nil {
		t.Fatal(err)
	}
	playlist, err := servertest.Playlists(st).Create(ctx, ana, "rock")
	if err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"a", "b", "c", "d"} {
		song, _, err := servertest.Songs(st).Add(ctx, songs.Song{Title: title, Mime: "audio/mpeg"}, strings.NewReader(title), 1)
		if err != nil {
			t.Fatal(err)
		}
		if err := servertest.Playlists(st).AddSong(ctx, ana, playlist, song); err != nil {
			t.Fatal(err)
		}
	}
	steps := []struct {
		name     string
		userID   int64
		position int
		wantErr  error
		want     string
	}{
		{"another user", bia, 1, apperr.ErrNotFound, "abcd"},
		{"negative position", ana, -1, apperr.ErrNotFound, "abcd"},
		{"past the end", ana, 4, apperr.ErrNotFound, "abcd"},
		{"middle", ana, 1, nil, "acd"},
		// Only works if the previous removal left no hole at position 1.
		{"same position again", ana, 1, nil, "ad"},
		{"last", ana, 1, nil, "a"},
		{"only one left", ana, 0, nil, ""},
	}
	for _, step := range steps {
		err := servertest.Playlists(st).RemoveTrack(ctx, step.userID, playlist, step.position)
		if !errors.Is(err, step.wantErr) {
			t.Errorf("%s: got err %v, want %v", step.name, err, step.wantErr)
		}
		if got := playlistTitles(t, st, ana, playlist); got != step.want {
			t.Errorf("%s: got %q, want %q", step.name, got, step.want)
		}
	}
}

func TestMoveInPlaylist(t *testing.T) {
	st, ana := storeWithUser(t)
	ctx := context.Background()
	bia, err := servertest.Accounts(st).CreateUser(ctx, "bia", "hash")
	if err != nil {
		t.Fatal(err)
	}
	var added []int64
	for _, title := range []string{"a", "b", "c", "d"} {
		song, _, err := servertest.Songs(st).Add(ctx, songs.Song{Title: title, Mime: "audio/mpeg"}, strings.NewReader(title), 1)
		if err != nil {
			t.Fatal(err)
		}
		added = append(added, song)
	}

	tests := []struct {
		name     string
		userID   int64
		from, to int
		wantErr  error
		want     string
	}{
		{"forward", ana, 0, 2, nil, "bcad"},
		{"backward", ana, 2, 0, nil, "cabd"},
		{"end to end", ana, 0, 3, nil, "bcda"},
		{"neighbours", ana, 1, 2, nil, "acbd"},
		{"same place", ana, 1, 1, nil, "abcd"},
		{"another user", bia, 0, 2, apperr.ErrNotFound, "abcd"},
		{"from past the end", ana, 4, 0, apperr.ErrNotFound, "abcd"},
		{"to past the end", ana, 0, 4, apperr.ErrNotFound, "abcd"},
		{"negative position", ana, -1, 0, apperr.ErrNotFound, "abcd"},
	}
	for _, tt := range tests {
		playlist, err := servertest.Playlists(st).Create(ctx, ana, tt.name)
		if err != nil {
			t.Fatal(err)
		}
		for _, song := range added {
			if err := servertest.Playlists(st).AddSong(ctx, ana, playlist, song); err != nil {
				t.Fatal(err)
			}
		}
		err = servertest.Playlists(st).MoveTrack(ctx, tt.userID, playlist, tt.from, tt.to)
		if !errors.Is(err, tt.wantErr) {
			t.Errorf("%s: got err %v, want %v", tt.name, err, tt.wantErr)
		}
		if got := playlistTitles(t, st, ana, playlist); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}

// playlistTitles concatenates the song titles of a playlist in playing order.
func playlistTitles(t *testing.T, st *store.Store, userID, playlistID int64) string {
	t.Helper()
	songs, _, err := servertest.Playlists(st).Page(context.Background(), userID, playlistID, -1, 10)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, song := range songs {
		b.WriteString(song.Title)
	}
	return b.String()
}

func TestPlaylistPageStartsAfterAPosition(t *testing.T) {
	st, ana := storeWithUser(t)
	ctx := context.Background()
	playlist, err := servertest.Playlists(st).Create(ctx, ana, "p")
	if err != nil {
		t.Fatal(err)
	}
	for _, title := range "cab" {
		id, _, err := servertest.Songs(st).Add(ctx, songs.Song{Title: string(title), Mime: "audio/mpeg"}, strings.NewReader(string(title)), 1)
		if err != nil {
			t.Fatal(err)
		}
		if err := servertest.Playlists(st).AddSong(ctx, ana, playlist, id); err != nil {
			t.Fatal(err)
		}
	}

	page, total, err := servertest.Playlists(st).Page(ctx, ana, playlist, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 1 || page[0].Title != "a" || total != 3 {
		t.Fatalf("got %+v of %d, want only a of 3", page, total)
	}
	if _, _, err := servertest.Playlists(st).Page(ctx, ana+1, playlist, -1, 1); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("page of someone else's playlist: got err %v, want ErrNotFound", err)
	}
}

func TestDeleteSongRemovesItFromPlaylists(t *testing.T) {
	st, ana := storeWithUser(t)
	ctx := context.Background()
	bia, err := servertest.Accounts(st).CreateUser(ctx, "bia", "hash")
	if err != nil {
		t.Fatal(err)
	}
	added := map[rune]int64{}
	for _, title := range "abc" {
		id, _, err := servertest.Songs(st).Add(ctx, songs.Song{Title: string(title), Mime: "audio/mpeg"}, strings.NewReader(string(title)), 1)
		if err != nil {
			t.Fatal(err)
		}
		added[title] = id
	}
	playlistOf := func(userID int64, titles string) int64 {
		t.Helper()
		id, err := servertest.Playlists(st).Create(ctx, userID, titles)
		if err != nil {
			t.Fatal(err)
		}
		for _, title := range titles {
			if err := servertest.Playlists(st).AddSong(ctx, userID, id, added[title]); err != nil {
				t.Fatal(err)
			}
		}
		return id
	}
	// Repeated, adjacent and last, so closing one gap moves another occurrence.
	anas := playlistOf(ana, "abbcb")
	bias := playlistOf(bia, "cbc")

	if err := servertest.Songs(st).Delete(ctx, added['b']); err != nil {
		t.Fatal(err)
	}
	if got := playlistTitles(t, st, ana, anas); got != "ac" {
		t.Errorf("ana's playlist: got %q, want %q", got, "ac")
	}
	if got := playlistTitles(t, st, bia, bias); got != "cc" {
		t.Errorf("bia's playlist: got %q, want %q", got, "cc")
	}
	// Listing hides gaps; addressing the second track by position does not.
	if err := servertest.Playlists(st).RemoveTrack(ctx, ana, anas, 1); err != nil {
		t.Errorf("remove position 1 after DeleteSong: %v", err)
	}
	if _, err := servertest.Songs(st).Get(ctx, added['b']); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("Song of a deleted song: got err %v, want ErrNotFound", err)
	}
	if err := servertest.Songs(st).Delete(ctx, added['b']); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("DeleteSong twice: got err %v, want ErrNotFound", err)
	}
}
