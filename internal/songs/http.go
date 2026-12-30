package songs

import (
	"context"
	"embed"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/paulosergioamorim/networking-quic-go/internal/web"
)

//go:embed templates
var templateFS embed.FS

var views = web.NewViews(templateFS)

// PlaylistChoice is a playlist that a song of the catalog can be added to.
type PlaylistChoice struct {
	ID   int64
	Name string
}

// PlaylistsFunc lists the playlists of userID.
type PlaylistsFunc func(ctx context.Context, userID int64) ([]PlaylistChoice, error)

// catalogPage is what catalog.html shows.
type catalogPage struct {
	Sort      Sort
	Playlists []PlaylistChoice // of the user
	Total     int              // songs in the catalog, not only in Rows
	Rows      []row
	First     bool        // whether Rows start the catalog
	More      string      // path of the rows that follow, if any
	Nav       web.Sidebar // Nav.Admin may also edit titles and artists
}

// row is what the song-row template shows.
type row struct {
	Song
	Sort      Sort
	Playlists []PlaylistChoice // of the user, to add the song to
	Admin     bool
	Removable bool
}

// Routes registers the catalog page, its further rows and the removal of songs.
func Routes(mux *http.ServeMux, svc *Service, playlists PlaylistsFunc) {
	mux.Handle("GET /{$}", showCatalog(svc, playlists, "catalog.html"))
	mux.Handle("GET /songs", showCatalog(svc, playlists, "catalog_rows"))
	mux.Handle("DELETE /songs/{id}", removeSong(svc))
}

func showCatalog(svc *Service, playlists PlaylistsFunc, template string) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		page, err := loadCatalogPage(r, svc, playlists)
		if err != nil {
			return err
		}
		views.Render(w, template, page)
		return nil
	}
}

// removeSong removes a song at the request of who uploaded it. htmx removes its
// row, and the answer brings the new count. To anyone else the song is not found.
func removeSong(svc *Service) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := web.PathID(r)
		if err != nil {
			return err
		}
		if err := svc.Delete(r.Context(), id, UploadedBy(web.UserID(r))); err != nil {
			return err
		}
		total, err := svc.Count(r.Context())
		if err != nil {
			return err
		}
		views.Render(w, "song-count-oob", total)
		return nil
	}
}

// cursor is the song the query names as the last one already listed, if any.
func cursor(r *http.Request) *Song {
	q := r.URL.Query()
	id, err := strconv.ParseInt(q.Get("id"), 10, 64)
	if err != nil {
		return nil
	}
	return &Song{ID: id, Title: q.Get("title"), Artist: q.Get("artist")}
}

// loadCatalogPage reads the page of the catalog that the query of r asks for, as its user
// sees it.
func loadCatalogPage(r *http.Request, svc *Service, playlistsOf PlaylistsFunc) (catalogPage, error) {
	sort := ParseSort(r.URL.Query().Get("sort"))
	after := cursor(r)
	listing, err := svc.List(r.Context(), sort, after)
	if err != nil {
		return catalogPage{}, err
	}
	user := web.RequestUser(r)
	playlists, err := playlistsOf(r.Context(), user.ID)
	if err != nil {
		return catalogPage{}, fmt.Errorf("list playlists: %w", err)
	}
	page := catalogPage{
		Sort:      sort,
		Playlists: playlists,
		Total:     listing.Total,
		First:     after == nil,
		Nav:       web.SidebarFor(r, "catalog"),
	}
	if listing.More {
		last := listing.Songs[len(listing.Songs)-1]
		page.More = "/songs?" + url.Values{
			"sort":   {string(sort)},
			"id":     {strconv.FormatInt(last.ID, 10)},
			"title":  {last.Title},
			"artist": {last.Artist},
		}.Encode()
	}
	for _, song := range listing.Songs {
		page.Rows = append(page.Rows, row{Song: song, Sort: sort, Playlists: playlists,
			Admin: user.Admin, Removable: song.UploadedBy == user.ID})
	}
	return page, nil
}
