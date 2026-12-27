package catalog

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/paulosergioamorim/networking-quic-go/internal/server/shared"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

const pageSize = 50

// Page is what catalog.html shows.
type Page struct {
	Sort      store.Sort
	Playlists []store.Playlist // of the user
	Total     int              // songs in the catalog, not only in Rows
	Rows      []Row
	More      string         // path of the rows that follow, if any
	Nav       shared.Sidebar // Nav.Admin may also edit titles and artists
}

// Row is what the song-row template shows.
type Row struct {
	store.Song
	Sort      store.Sort
	Playlists []store.Playlist // of the user, to add the song to
	Admin     bool
	Removable bool
}

// SortOf is the order the query of r asks for, by title unless by artist.
func SortOf(r *http.Request) store.Sort {
	if r.URL.Query().Get("sort") == string(store.ByArtist) {
		return store.ByArtist
	}
	return store.ByTitle
}

// cursor is the song the query names as the last one already listed, if any.
func cursor(r *http.Request) *store.Song {
	q := r.URL.Query()
	id, err := strconv.ParseInt(q.Get("id"), 10, 64)
	if err != nil {
		return nil
	}
	return &store.Song{ID: id, Title: q.Get("title"), Artist: q.Get("artist")}
}

// load reads the page of the catalog that the query of r asks for, as its user
// sees it.
func load(r *http.Request, st *store.Store) (Page, error) {
	sort := SortOf(r)
	// One more than shown, to know whether another page follows.
	songs, err := st.SongsPage(r.Context(), sort, cursor(r), pageSize+1)
	if err != nil {
		return Page{}, err
	}
	total, err := st.CountSongs(r.Context())
	if err != nil {
		return Page{}, err
	}
	playlists, err := st.Playlists(r.Context(), shared.UserID(r))
	if err != nil {
		return Page{}, fmt.Errorf("list playlists: %w", err)
	}
	nav, err := shared.SidebarFor(r, st, "catalog")
	if err != nil {
		return Page{}, err
	}
	page := Page{Sort: sort, Total: total, Nav: nav, Playlists: playlists}
	if len(songs) > pageSize {
		songs = songs[:pageSize]
		last := songs[pageSize-1]
		page.More = "/songs?" + url.Values{
			"sort":   {string(sort)},
			"id":     {strconv.FormatInt(last.ID, 10)},
			"title":  {last.Title},
			"artist": {last.Artist},
		}.Encode()
	}
	for _, song := range songs {
		page.Rows = append(page.Rows, Row{Song: song, Sort: sort, Playlists: playlists,
			Admin: nav.Admin, Removable: song.UploadedBy == shared.UserID(r)})
	}
	return page, nil
}
