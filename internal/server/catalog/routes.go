package catalog

import (
	"errors"
	"net/http"

	"github.com/paulosergioamorim/networking-quic-go/internal/server/shared"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

// Routes registers the catalog page, its further rows and the removal of songs.
func Routes(mux *http.ServeMux, st *store.Store) {
	mux.HandleFunc("GET /{$}", catalog(st, "catalog.html"))
	mux.HandleFunc("GET /songs", catalog(st, "catalog_rows"))
	mux.HandleFunc("DELETE /songs/{id}", removeSong(st))
}

func catalog(st *store.Store, template string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, err := load(r, st)
		if err != nil {
			shared.ServerError(w, "catalog", err)
			return
		}
		// The first rows replace the list, so the count goes along.
		shared.Render(w, template, struct {
			Page
			First bool
		}{page, cursor(r) == nil})
	}
}

// removeSong removes a song at the request of who uploaded it. htmx removes its
// row, and the answer brings the new count. To anyone else the song is not found.
func removeSong(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := shared.PathID(r)
		if !ok {
			shared.NotFound(w)
			return
		}
		err := st.DeleteSong(r.Context(), id, store.UploadedBy(shared.UserID(r)))
		if errors.Is(err, store.ErrNotFound) {
			shared.NotFound(w)
			return
		}
		var total int
		if err == nil {
			total, err = st.CountSongs(r.Context())
		}
		if err != nil {
			shared.ServerError(w, "delete song", err)
			return
		}
		shared.Render(w, "song-count-oob", total)
	}
}
