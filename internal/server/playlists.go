package server

import (
	"net/http"
	"strings"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

func addPlaylistRoutes(mux *http.ServeMux, st *store.Store) {
	mux.HandleFunc("GET /playlists", listPlaylists(st))
	mux.HandleFunc("POST /playlists", createPlaylist(st))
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

func renderPlaylists(w http.ResponseWriter, r *http.Request, st *store.Store, code int, formError string) {
	playlists, err := st.Playlists(r.Context(), sessionUserID(r))
	if err != nil {
		serverError(w, "list playlists", err)
		return
	}
	renderStatus(w, code, "playlists.html", playlistsPage{Playlists: playlists, Error: formError})
}
