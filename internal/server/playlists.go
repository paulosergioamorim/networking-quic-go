package server

import (
	"net/http"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

func addPlaylistRoutes(mux *http.ServeMux, st *store.Store) {
	mux.HandleFunc("GET /playlists", listPlaylists(st))
	mux.HandleFunc("POST /playlists", createPlaylist(st))
}

func listPlaylists(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playlists, err := st.Playlists(r.Context(), sessionUserID(r))
		if err != nil {
			serverError(w, "list playlists", err)
			return
		}
		render(w, "playlists.html", playlists)
	}
}

func createPlaylist(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, err := st.CreatePlaylist(r.Context(), sessionUserID(r), r.PostFormValue("name")); err != nil {
			serverError(w, "create playlist", err)
			return
		}
		http.Redirect(w, r, "/playlists", http.StatusSeeOther)
	}
}
