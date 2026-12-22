package server

import (
	"errors"
	"net/http"
	"strings"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

func addPlaylistRoutes(mux *http.ServeMux, st *store.Store) {
	mux.HandleFunc("GET /playlists", listPlaylists(st))
	mux.HandleFunc("POST /playlists", createPlaylist(st))
	mux.HandleFunc("GET /playlists/{id}", showPlaylist(st))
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
		render(w, "playlist.html", playlistPage{Name: playlist.Name, Songs: songs})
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
