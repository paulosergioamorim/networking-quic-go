package server

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

func addPlaylistRoutes(mux *http.ServeMux, st *store.Store) {
	mux.HandleFunc("GET /playlists", listPlaylists(st))
	mux.HandleFunc("POST /playlists", createPlaylist(st))
	mux.HandleFunc("GET /playlists/{id}", showPlaylist(st))
	mux.HandleFunc("DELETE /playlists/{id}/tracks/{position}", removeTrack(st))
	mux.HandleFunc("POST /playlists/{id}/tracks/{position}/move", moveTrack(st))
	mux.HandleFunc("POST /songs/{id}/playlists", addToPlaylist(st))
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
		name := strings.TrimSpace(r.PostFormValue("name"))
		if name == "" {
			renderPlaylists(w, r, st, http.StatusUnprocessableEntity, "Dê um nome à playlist.")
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
}

func showPlaylist(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(r)
		if !ok {
			notFound(w)
			return
		}
		renderPlaylist(w, r, st, id)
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
		renderPlaylist(w, r, st, id)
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
		renderPlaylist(w, r, st, id)
	}
}

func renderPlaylist(w http.ResponseWriter, r *http.Request, st *store.Store, id int64) {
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
	render(w, "playlist.html", playlistPage{ID: id, Name: playlist.Name, Songs: songs})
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
