package playlists

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
	"github.com/paulosergioamorim/networking-quic-go/internal/web"
)

// Routes registers the playlist pages and what changes them.
func Routes(mux *http.ServeMux, st *store.Store) {
	mux.HandleFunc("GET /playlists", listPlaylists(st))
	mux.HandleFunc("POST /playlists", createPlaylist(st))
	mux.HandleFunc("GET /playlists/{id}", showPlaylist(st))
	mux.HandleFunc("GET /playlists/{id}/tracks", moreTracks(st))
	mux.HandleFunc("PUT /playlists/{id}", renamePlaylist(st))
	mux.HandleFunc("DELETE /playlists/{id}", deletePlaylist(st))
	mux.HandleFunc("DELETE /playlists/{id}/tracks/{position}", removeTrack(st))
	mux.HandleFunc("POST /playlists/{id}/tracks/{position}/move", moveTrack(st))
	mux.HandleFunc("POST /songs/{id}/playlists", addToPlaylist(st))
}

// playlistName reads the name field of a playlist form.
func playlistName(r *http.Request) string {
	return strings.TrimSpace(r.PostFormValue("name"))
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
		if _, err := st.CreatePlaylist(r.Context(), web.UserID(r), name); err != nil {
			web.ServerError(w, "create playlist", err)
			return
		}
		http.Redirect(w, r, "/playlists", http.StatusSeeOther)
	}
}

func showPlaylist(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := web.PathID(r)
		if !ok {
			web.NotFound(w)
			return
		}
		renderPlaylist(w, r, st, id, pageSize, http.StatusOK, "")
	}
}

// moreTracks answers with the rows that follow position ?after.
func moreTracks(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := web.PathID(r)
		after, err := strconv.Atoi(r.URL.Query().Get("after"))
		if !ok || err != nil {
			web.NotFound(w)
			return
		}
		page := playlistPage{ID: id}
		err = page.tracksAfter(r, st, after, pageSize)
		if errors.Is(err, store.ErrNotFound) {
			web.NotFound(w)
			return
		}
		if err != nil {
			web.ServerError(w, "more tracks", err)
			return
		}
		views.Render(w, "track-rows", page)
	}
}

func renamePlaylist(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := web.PathID(r)
		if !ok {
			web.NotFound(w)
			return
		}
		name := playlistName(r)
		if name == "" {
			// Someone else's playlist is still a 404 here.
			renderPlaylist(w, r, st, id, shownTracks(r, 0), http.StatusUnprocessableEntity, unnamedPlaylist)
			return
		}
		err := st.RenamePlaylist(r.Context(), web.UserID(r), id, name)
		if errors.Is(err, store.ErrNotFound) {
			web.NotFound(w)
			return
		}
		if err != nil {
			web.ServerError(w, "rename playlist", err)
			return
		}
		renderPlaylist(w, r, st, id, shownTracks(r, 0), http.StatusOK, "")
	}
}

// deletePlaylist answers with the list of playlists, which htmx swaps in place of
// the page that is gone.
func deletePlaylist(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := web.PathID(r)
		if !ok {
			web.NotFound(w)
			return
		}
		err := st.DeletePlaylist(r.Context(), web.UserID(r), id)
		if errors.Is(err, store.ErrNotFound) {
			web.NotFound(w)
			return
		}
		if err != nil {
			web.ServerError(w, "delete playlist", err)
			return
		}
		renderPlaylists(w, r, st, http.StatusOK, "")
	}
}

// removeTrack answers with the updated page, of which htmx swaps in the content.
func removeTrack(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := web.PathID(r)
		position, err := strconv.Atoi(r.PathValue("position"))
		if !ok || err != nil {
			web.NotFound(w)
			return
		}
		err = st.RemoveFromPlaylist(r.Context(), web.UserID(r), id, position)
		if errors.Is(err, store.ErrNotFound) {
			web.NotFound(w)
			return
		}
		if err != nil {
			web.ServerError(w, "remove track", err)
			return
		}
		renderPlaylist(w, r, st, id, shownTracks(r, 0), http.StatusOK, "")
	}
}

// moveTrack moves the track at {position} to the position in the field "to".
func moveTrack(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := web.PathID(r)
		from, fromErr := strconv.Atoi(r.PathValue("position"))
		to, toErr := strconv.Atoi(r.PostFormValue("to"))
		if !ok || fromErr != nil || toErr != nil {
			web.NotFound(w)
			return
		}
		err := st.MoveInPlaylist(r.Context(), web.UserID(r), id, from, to)
		if errors.Is(err, store.ErrNotFound) {
			web.NotFound(w)
			return
		}
		if err != nil {
			web.ServerError(w, "move track", err)
			return
		}
		renderPlaylist(w, r, st, id, shownTracks(r, max(from, to)), http.StatusOK, "")
	}
}

// addToPlaylist answers with a fragment that htmx puts in the song's row, so the
// page, and the music with it, stays.
func addToPlaylist(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		songID, ok := web.PathID(r)
		playlistID, err := strconv.ParseInt(r.PostFormValue("playlist"), 10, 64)
		if !ok || err != nil {
			web.NotFound(w)
			return
		}
		err = st.AddToPlaylist(r.Context(), web.UserID(r), playlistID, songID)
		var playlist store.Playlist
		if err == nil {
			playlist, err = st.Playlist(r.Context(), web.UserID(r), playlistID)
		}
		if errors.Is(err, store.ErrNotFound) {
			web.NotFound(w)
			return
		}
		if err != nil {
			web.ServerError(w, "add to playlist", err)
			return
		}
		views.Render(w, "added.html", playlist.Name)
	}
}
