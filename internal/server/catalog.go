package server

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

func addCatalogRoutes(mux *http.ServeMux, st *store.Store) {
	mux.HandleFunc("GET /{$}", catalog(st))
}

// catalogPage is what catalog.html shows.
type catalogPage struct {
	Songs     []store.Song
	Playlists []store.Playlist // of the user, to add songs to
	Nav       sidebar          // Nav.Admin may also edit titles and artists
}

// songRow is what the song-row template shows.
type songRow struct {
	Number int // 1-based position in the catalog
	store.Song
	Playlists []store.Playlist
	Admin     bool
}

// Rows are the rows of the track list, in the order of Songs.
func (p catalogPage) Rows() []songRow {
	rows := make([]songRow, len(p.Songs))
	for i, song := range p.Songs {
		rows[i] = songRow{Number: i + 1, Song: song, Playlists: p.Playlists, Admin: p.Nav.Admin}
	}
	return rows
}

func loadCatalog(r *http.Request, st *store.Store) (catalogPage, error) {
	songs, err := st.Songs(r.Context())
	if err != nil {
		return catalogPage{}, fmt.Errorf("list songs: %w", err)
	}
	playlists, err := st.Playlists(r.Context(), sessionUserID(r))
	if err != nil {
		return catalogPage{}, fmt.Errorf("list playlists: %w", err)
	}
	nav, err := sidebarFor(r, st, "catalog")
	if err != nil {
		return catalogPage{}, err
	}
	return catalogPage{Songs: songs, Playlists: playlists, Nav: nav}, nil
}

func catalog(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, err := loadCatalog(r, st)
		if err != nil {
			serverError(w, "catalog", err)
			return
		}
		render(w, "catalog.html", page)
	}
}

// pathID parses the {id} path wildcard, a row id.
func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil
}
