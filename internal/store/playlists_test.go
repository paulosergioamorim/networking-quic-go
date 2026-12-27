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

	songs, _, err := st.PlaylistPage(ctx, ana, playlist, -1, 10)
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
	if _, _, err := st.PlaylistPage(ctx, bia, playlist, -1, 10); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("PlaylistPage of another user: got err %v, want ErrNotFound", err)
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
	if _, _, err := st.PlaylistPage(ctx, ana, playlist, -1, 10); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("PlaylistPage of a deleted playlist: got err %v, want ErrNotFound", err)
	}

	// SQLite hands the freed id to the next playlist, which would inherit any track left behind.
	next, err := st.CreatePlaylist(ctx, ana, "jazz")
	if err != nil {
		t.Fatal(err)
	}
	songs, _, err := st.PlaylistPage(ctx, ana, next, -1, 10)
	if err != nil || len(songs) != 0 {
		t.Errorf("PlaylistPage of a new playlist: got %+v, err %v; want none", songs, err)
	}
}

func TestRemoveFromPlaylistClosesTheGap(t *testing.T) {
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
	for _, title := range []string{"a", "b", "c", "d"} {
		song, _, err := st.AddSong(ctx, store.Song{Title: title, Mime: "audio/mpeg"}, strings.NewReader(title), 1)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.AddToPlaylist(ctx, ana, playlist, song); err != nil {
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
		{"another user", bia, 1, store.ErrNotFound, "abcd"},
		{"negative position", ana, -1, store.ErrNotFound, "abcd"},
		{"past the end", ana, 4, store.ErrNotFound, "abcd"},
		{"middle", ana, 1, nil, "acd"},
		// Only works if the previous removal left no hole at position 1.
		{"same position again", ana, 1, nil, "ad"},
		{"last", ana, 1, nil, "a"},
		{"only one left", ana, 0, nil, ""},
	}
	for _, step := range steps {
		err := st.RemoveFromPlaylist(ctx, step.userID, playlist, step.position)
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
	bia, err := st.CreateUser(ctx, "bia", "hash")
	if err != nil {
		t.Fatal(err)
	}
	var songs []int64
	for _, title := range []string{"a", "b", "c", "d"} {
		song, _, err := st.AddSong(ctx, store.Song{Title: title, Mime: "audio/mpeg"}, strings.NewReader(title), 1)
		if err != nil {
			t.Fatal(err)
		}
		songs = append(songs, song)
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
		{"another user", bia, 0, 2, store.ErrNotFound, "abcd"},
		{"from past the end", ana, 4, 0, store.ErrNotFound, "abcd"},
		{"to past the end", ana, 0, 4, store.ErrNotFound, "abcd"},
		{"negative position", ana, -1, 0, store.ErrNotFound, "abcd"},
	}
	for _, tt := range tests {
		playlist, err := st.CreatePlaylist(ctx, ana, tt.name)
		if err != nil {
			t.Fatal(err)
		}
		for _, song := range songs {
			if err := st.AddToPlaylist(ctx, ana, playlist, song); err != nil {
				t.Fatal(err)
			}
		}
		err = st.MoveInPlaylist(ctx, tt.userID, playlist, tt.from, tt.to)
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
	songs, _, err := st.PlaylistPage(context.Background(), userID, playlistID, -1, 10)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, song := range songs {
		b.WriteString(song.Title)
	}
	return b.String()
}

func TestDeleteSongRemovesItFromPlaylists(t *testing.T) {
	st, ana := storeWithUser(t)
	ctx := context.Background()
	bia, err := st.CreateUser(ctx, "bia", "hash")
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
	bia, err := st.CreateUser(ctx, "bia", "hash")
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
