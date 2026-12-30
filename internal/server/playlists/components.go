package playlists

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
	"github.com/paulosergioamorim/networking-quic-go/internal/web"
)

const (
	unnamedPlaylist = "Dê um nome à playlist."
	pageSize        = 50
)

// playlistsPage is what playlists.html shows.
type playlistsPage struct {
	Nav       web.Sidebar
	Playlists []store.Playlist
	Error     string
}

// playlistPage is what playlist.html shows.
type playlistPage struct {
	Nav    web.Sidebar
	ID     int64
	Name   string
	Total  int // tracks in the playlist, not only in Tracks
	Tracks []track
	More   string // path of the rows that follow, if any
	Error  string
}

// track is what the track-row template shows.
type track struct {
	songs.Song
	PlaylistID      int64
	Position, Total int
}

// tracksAfter reads up to limit tracks after position after into page.
func (page *playlistPage) tracksAfter(r *http.Request, st *store.Store, after, limit int) error {
	tracks, total, err := st.PlaylistPage(r.Context(), web.UserID(r), page.ID, after, limit)
	if err != nil {
		return err
	}
	page.Total = total
	for i, song := range tracks {
		page.Tracks = append(page.Tracks, track{Song: song, PlaylistID: page.ID, Position: after + 1 + i, Total: total})
	}
	if last := after + len(tracks); len(tracks) > 0 && last+1 < total {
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
func renderPlaylist(w http.ResponseWriter, r *http.Request, st *store.Store, id int64, limit, code int, formError string) error {
	playlist, err := st.Playlist(r.Context(), web.UserID(r), id)
	if err != nil {
		return err
	}
	page := playlistPage{Nav: web.SidebarFor(r, "playlists"), ID: id, Name: playlist.Name, Error: formError}
	if err := page.tracksAfter(r, st, -1, limit); err != nil {
		return err
	}
	views.RenderStatus(w, code, "playlist.html", page)
	return nil
}

func renderPlaylists(w http.ResponseWriter, r *http.Request, st *store.Store, code int, formError string) error {
	playlists, err := st.Playlists(r.Context(), web.UserID(r))
	if err != nil {
		return err
	}
	views.RenderStatus(w, code, "playlists.html", playlistsPage{Nav: web.SidebarFor(r, "playlists"), Playlists: playlists, Error: formError})
	return nil
}
