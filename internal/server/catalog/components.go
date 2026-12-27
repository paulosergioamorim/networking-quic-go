package catalog

import (
	"fmt"
	"net/http"

	"github.com/paulosergioamorim/networking-quic-go/internal/server/shared"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

// Page is what catalog.html shows.
type Page struct {
	Songs     []store.Song
	Playlists []store.Playlist // of the user, to add songs to
	Nav       shared.Sidebar   // Nav.Admin may also edit titles and artists
	UserID    int64            // may remove the songs they uploaded
}

// Row is what the song-row template shows.
type Row struct {
	Number int // 1-based position in the catalog
	store.Song
	Playlists []store.Playlist
	Admin     bool
	Removable bool
}

// Rows are the rows of the track list, in the order of Songs.
func (p Page) Rows() []Row {
	rows := make([]Row, len(p.Songs))
	for i, song := range p.Songs {
		rows[i] = Row{Number: i + 1, Song: song, Playlists: p.Playlists, Admin: p.Nav.Admin, Removable: song.UploadedBy == p.UserID}
	}
	return rows
}

// Load reads the catalog as the user of r sees it.
func Load(r *http.Request, st *store.Store) (Page, error) {
	songs, err := st.Songs(r.Context())
	if err != nil {
		return Page{}, fmt.Errorf("list songs: %w", err)
	}
	playlists, err := st.Playlists(r.Context(), shared.UserID(r))
	if err != nil {
		return Page{}, fmt.Errorf("list playlists: %w", err)
	}
	nav, err := shared.SidebarFor(r, st, "catalog")
	if err != nil {
		return Page{}, err
	}
	return Page{Songs: songs, Playlists: playlists, Nav: nav, UserID: shared.UserID(r)}, nil
}
