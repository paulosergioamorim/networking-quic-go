package server

import (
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
	Admin     bool             // may edit titles and artists
}

func catalog(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		songs, err := st.Songs(r.Context())
		if err != nil {
			serverError(w, "list songs", err)
			return
		}
		playlists, err := st.Playlists(r.Context(), sessionUserID(r))
		if err != nil {
			serverError(w, "list playlists", err)
			return
		}
		admin, err := st.IsAdmin(r.Context(), sessionUserID(r))
		if err != nil {
			serverError(w, "catalog", err)
			return
		}
		render(w, "catalog.html", catalogPage{Songs: songs, Playlists: playlists, Admin: admin})
	}
}

// pathID parses the {id} path wildcard, a row id.
func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil
}
