package server

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

func addPlaylistRoutes(mux *http.ServeMux, st *store.Store) {
	mux.HandleFunc("GET /playlists", listPlaylists(st))
	mux.HandleFunc("POST /playlists", createPlaylist(st))
	mux.HandleFunc("GET /playlists/{id}", showPlaylist(st))
	mux.HandleFunc("GET /playlists/{id}/player/{position}", playlistPlayer(st))
	mux.HandleFunc("PUT /playlists/{id}", renamePlaylist(st))
	mux.HandleFunc("DELETE /playlists/{id}", deletePlaylist(st))
	mux.HandleFunc("DELETE /playlists/{id}/tracks/{position}", removeTrack(st))
	mux.HandleFunc("POST /playlists/{id}/tracks/{position}/move", moveTrack(st))
	mux.HandleFunc("POST /songs/{id}/playlists", addToPlaylist(st))
}

const unnamedPlaylist = "Dê um nome à playlist."

// playlistName reads the name field of a playlist form.
func playlistName(r *http.Request) string {
	return strings.TrimSpace(r.PostFormValue("name"))
}

// playlistsPage is what playlists.html shows.
type playlistsPage struct {
	Playlists []store.Playlist
	Error     string
}

func listPlaylists(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		renderPlaylists(w, r, st, http.StatusOK, "")
	}
}

func createPlaylist(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := playlistName(r)
		if name == "" {
			renderPlaylists(w, r, st, http.StatusUnprocessableEntity, unnamedPlaylist)
			return
		}
		if _, err := st.CreatePlaylist(r.Context(), sessionUserID(r), name); err != nil {
			serverError(w, "create playlist", err)
			return
		}
		http.Redirect(w, r, "/playlists", http.StatusSeeOther)
	}
}

// playlistPage is what playlist.html shows.
type playlistPage struct {
	ID    int64
	Name  string
	Songs []store.Song
	Error string
}

func showPlaylist(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(r)
		if !ok {
			notFound(w)
			return
		}
		renderPlaylist(w, r, st, id, http.StatusOK, "")
	}
}

func renamePlaylist(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(r)
		if !ok {
			notFound(w)
			return
		}
		name := playlistName(r)
		if name == "" {
			// Someone else's playlist is still a 404 here.
			renderPlaylist(w, r, st, id, http.StatusUnprocessableEntity, unnamedPlaylist)
			return
		}
		err := st.RenamePlaylist(r.Context(), sessionUserID(r), id, name)
		if errors.Is(err, store.ErrNotFound) {
			notFound(w)
			return
		}
		if err != nil {
			serverError(w, "rename playlist", err)
			return
		}
		renderPlaylist(w, r, st, id, http.StatusOK, "")
	}
}

// deletePlaylist answers with the list of playlists, which htmx swaps in place of
// the page that is gone.
func deletePlaylist(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(r)
		if !ok {
			notFound(w)
			return
		}
		err := st.DeletePlaylist(r.Context(), sessionUserID(r), id)
		if errors.Is(err, store.ErrNotFound) {
			notFound(w)
			return
		}
		if err != nil {
			serverError(w, "delete playlist", err)
			return
		}
		renderPlaylists(w, r, st, http.StatusOK, "")
	}
}

// playlistPlayer is the player of the track at {position}, which asks for the
// following position when the track ends, unless it is the last.
func playlistPlayer(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(r)
		position, err := strconv.Atoi(r.PathValue("position"))
		if !ok || err != nil {
			notFound(w)
			return
		}
		songs, err := st.PlaylistSongs(r.Context(), sessionUserID(r), id)
		if errors.Is(err, store.ErrNotFound) || (err == nil && (position < 0 || position >= len(songs))) {
			notFound(w)
			return
		}
		if err != nil {
			serverError(w, "playlist player", err)
			return
		}
		var next string
		if position+1 < len(songs) {
			next = fmt.Sprintf("/playlists/%d/player/%d", id, position+1)
		}
		render(w, "player.html", playerData{Song: songs[position], Next: next})
	}
}

// removeTrack answers with the updated page, of which htmx swaps in the content.
func removeTrack(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(r)
		position, err := strconv.Atoi(r.PathValue("position"))
		if !ok || err != nil {
			notFound(w)
			return
		}
		err = st.RemoveFromPlaylist(r.Context(), sessionUserID(r), id, position)
		if errors.Is(err, store.ErrNotFound) {
			notFound(w)
			return
		}
		if err != nil {
			serverError(w, "remove track", err)
			return
		}
		renderPlaylist(w, r, st, id, http.StatusOK, "")
	}
}

// moveTrack moves the track at {position} to the position in the field "to".
func moveTrack(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(r)
		from, fromErr := strconv.Atoi(r.PathValue("position"))
		to, toErr := strconv.Atoi(r.PostFormValue("to"))
		if !ok || fromErr != nil || toErr != nil {
			notFound(w)
			return
		}
		err := st.MoveInPlaylist(r.Context(), sessionUserID(r), id, from, to)
		if errors.Is(err, store.ErrNotFound) {
			notFound(w)
			return
		}
		if err != nil {
			serverError(w, "move track", err)
			return
		}
		renderPlaylist(w, r, st, id, http.StatusOK, "")
	}
}

func renderPlaylist(w http.ResponseWriter, r *http.Request, st *store.Store, id int64, code int, formError string) {
	playlist, err := st.Playlist(r.Context(), sessionUserID(r), id)
	var songs []store.Song
	if err == nil {
		songs, err = st.PlaylistSongs(r.Context(), sessionUserID(r), id)
	}
	if errors.Is(err, store.ErrNotFound) {
		notFound(w)
		return
	}
	if err != nil {
		serverError(w, "show playlist", err)
		return
	}
	renderStatus(w, code, "playlist.html", playlistPage{ID: id, Name: playlist.Name, Songs: songs, Error: formError})
}

// addToPlaylist answers with a fragment that htmx puts in the song's row, so the
// page, and the music with it, stays.
func addToPlaylist(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		songID, ok := pathID(r)
		playlistID, err := strconv.ParseInt(r.PostFormValue("playlist"), 10, 64)
		if !ok || err != nil {
			notFound(w)
			return
		}
		err = st.AddToPlaylist(r.Context(), sessionUserID(r), playlistID, songID)
		var playlist store.Playlist
		if err == nil {
			playlist, err = st.Playlist(r.Context(), sessionUserID(r), playlistID)
		}
		if errors.Is(err, store.ErrNotFound) {
			notFound(w)
			return
		}
		if err != nil {
			serverError(w, "add to playlist", err)
			return
		}
		render(w, "added.html", playlist.Name)
	}
}

func renderPlaylists(w http.ResponseWriter, r *http.Request, st *store.Store, code int, formError string) {
	playlists, err := st.Playlists(r.Context(), sessionUserID(r))
	if err != nil {
		serverError(w, "list playlists", err)
		return
	}
	renderStatus(w, code, "playlists.html", playlistsPage{Playlists: playlists, Error: formError})
}
