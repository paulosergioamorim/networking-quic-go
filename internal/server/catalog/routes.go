package catalog

import (
	"net/http"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
	"github.com/paulosergioamorim/networking-quic-go/internal/web"
)

// Routes registers the catalog page, its further rows and the removal of songs.
func Routes(mux *http.ServeMux, st *store.Store) {
	mux.Handle("GET /{$}", catalog(st, "catalog.html"))
	mux.Handle("GET /songs", catalog(st, "catalog_rows"))
	mux.Handle("DELETE /songs/{id}", removeSong(st))
}

func catalog(st *store.Store, template string) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		page, err := load(r, st)
		if err != nil {
			return err
		}
		// The first rows replace the list, so the count goes along.
		views.Render(w, template, struct {
			Page
			First bool
		}{page, cursor(r) == nil})
		return nil
	}
}

// removeSong removes a song at the request of who uploaded it. htmx removes its
// row, and the answer brings the new count. To anyone else the song is not found.
func removeSong(st *store.Store) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := web.PathID(r)
		if err != nil {
			return err
		}
		if err := st.DeleteSong(r.Context(), id, store.UploadedBy(web.UserID(r))); err != nil {
			return err
		}
		total, err := st.CountSongs(r.Context())
		if err != nil {
			return err
		}
		views.Render(w, "song-count-oob", total)
		return nil
	}
}
