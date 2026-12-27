package playlists

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/paulosergioamorim/networking-quic-go/internal/server/shared"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

const (
	unnamedPlaylist = "Dê um nome à playlist."
	pageSize        = 50
)

// playlistsPage is what playlists.html shows.
type playlistsPage struct {
	Nav       shared.Sidebar
	Playlists []store.Playlist
	Error     string
}

// playlistPage is what playlist.html shows.
type playlistPage struct {
	Nav    shared.Sidebar
	ID     int64
	Name   string
	Total  int // tracks in the playlist, not only in Tracks
	Tracks []track
	More   string // path of the rows that follow, if any
	Error  string
}

// track is what the track-row template shows.
type track struct {
	store.Song
	PlaylistID      int64
	Position, Total int
}

// tracksAfter reads up to limit tracks after position after into page.
func (page *playlistPage) tracksAfter(r *http.Request, st *store.Store, after, limit int) error {
	songs, total, err := st.PlaylistPage(r.Context(), shared.UserID(r), page.ID, after, limit)
	if err != nil {
		return err
	}
	page.Total = total
	for i, song := range songs {
		page.Tracks = append(page.Tracks, track{Song: song, PlaylistID: page.ID, Position: after + 1 + i, Total: total})
	}
	if last := after + len(songs); len(songs) > 0 && last+1 < total {
		page.More = fmt.Sprintf("/playlists/%d/tracks?after=%d", page.ID, last)
	}
	return nil
}

// shownTracks is how many tracks to answer with after a change: those the page
// says it has loaded, and enough to include position, in whole pages.
func shownTracks(r *http.Request, position int) int {
	// A missing or malformed count is that of the first page.
	shown, _ := strconv.Atoi(r.FormValue("shown"))
	shown = max(shown, position+1, 1)
	return (shown + pageSize - 1) / pageSize * pageSize
}

// renderPlaylist answers with the whole page, holding the first limit tracks.
func renderPlaylist(w http.ResponseWriter, r *http.Request, st *store.Store, id int64, limit, code int, formError string) {
	playlist, err := st.Playlist(r.Context(), shared.UserID(r), id)
	page := playlistPage{ID: id, Name: playlist.Name, Error: formError}
	if err == nil {
		err = page.tracksAfter(r, st, -1, limit)
	}
	if errors.Is(err, store.ErrNotFound) {
		shared.NotFound(w)
		return
	}
	if err != nil {
		shared.ServerError(w, "show playlist", err)
		return
	}
	page.Nav, err = shared.SidebarFor(r, st, "playlists")
	if err != nil {
		shared.ServerError(w, "show playlist", err)
		return
	}
	shared.RenderStatus(w, code, "playlist.html", page)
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
