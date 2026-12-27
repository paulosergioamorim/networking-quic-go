package catalog

import (
	"errors"
	"net/http"

	"github.com/paulosergioamorim/networking-quic-go/internal/server/shared"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

// Routes registers the catalog page.
func Routes(mux *http.ServeMux, st *store.Store) {
	mux.HandleFunc("GET /{$}", catalog(st))
	mux.HandleFunc("DELETE /songs/{id}", removeSong(st))
}

func catalog(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, err := Load(r, st)
		if err != nil {
			shared.ServerError(w, "catalog", err)
			return
		}
		shared.Render(w, "catalog.html", page)
	}
}

// removeSong removes a song at the request of who uploaded it, and answers with
// the catalog, of which htmx swaps in the content. To anyone else the song is
// not found.
func removeSong(st *store.Store) http.HandlerFunc {
	show := catalog(st)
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
		if err != nil {
			shared.ServerError(w, "delete song", err)
			return
		}
		show(w, r)
	}
}
