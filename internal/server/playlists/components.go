package playlists

import (
	"errors"
	"net/http"

	"github.com/paulosergioamorim/networking-quic-go/internal/server/shared"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

const unnamedPlaylist = "Dê um nome à playlist."

// playlistsPage is what playlists.html shows.
type playlistsPage struct {
	Nav       shared.Sidebar
	Playlists []store.Playlist
	Error     string
}

// playlistPage is what playlist.html shows.
type playlistPage struct {
	Nav   shared.Sidebar
	ID    int64
	Name  string
	Songs []store.Song
	Error string
}

func renderPlaylist(w http.ResponseWriter, r *http.Request, st *store.Store, id int64, code int, formError string) {
	playlist, err := st.Playlist(r.Context(), shared.UserID(r), id)
	var songs []store.Song
	if err == nil {
		songs, err = st.PlaylistSongs(r.Context(), shared.UserID(r), id)
	}
	if errors.Is(err, store.ErrNotFound) {
		shared.NotFound(w)
		return
	}
	if err != nil {
		shared.ServerError(w, "show playlist", err)
		return
	}
	nav, err := shared.SidebarFor(r, st, "playlists")
	if err != nil {
		shared.ServerError(w, "show playlist", err)
		return
	}
	shared.RenderStatus(w, code, "playlist.html", playlistPage{Nav: nav, ID: id, Name: playlist.Name, Songs: songs, Error: formError})
}

func renderPlaylists(w http.ResponseWriter, r *http.Request, st *store.Store, code int, formError string) {
	playlists, err := st.Playlists(r.Context(), shared.UserID(r))
	if err != nil {
		shared.ServerError(w, "list playlists", err)
		return
	}
	nav, err := shared.SidebarFor(r, st, "playlists")
	if err != nil {
		shared.ServerError(w, "list playlists", err)
		return
	}
	shared.RenderStatus(w, code, "playlists.html", playlistsPage{Nav: nav, Playlists: playlists, Error: formError})
}
