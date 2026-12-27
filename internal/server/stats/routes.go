package stats

import (
	"net/http"

	"github.com/paulosergioamorim/networking-quic-go/internal/server/shared"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/tracking"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

// Routes registers the page about the user's own connection.
func Routes(mux *http.ServeMux, st *store.Store) {
	mux.HandleFunc("GET /stats", func(w http.ResponseWriter, r *http.Request) {
		nav, err := shared.SidebarFor(r, st, "stats")
		if err != nil {
			shared.ServerError(w, "stats", err)
			return
		}
		page := statsPage{Nav: nav}
		if t := tracking.RequestConn(r); t != nil {
			stats := t.Conn.ConnectionStats()
			page.Conn = &stats
		}
		shared.Render(w, "stats.html", page)
	})
}
