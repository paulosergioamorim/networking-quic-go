package catalog

import (
	"net/http"

	"github.com/paulosergioamorim/networking-quic-go/internal/server/shared"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

// Routes registers the catalog page.
func Routes(mux *http.ServeMux, st *store.Store) {
	mux.HandleFunc("GET /{$}", catalog(st))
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
