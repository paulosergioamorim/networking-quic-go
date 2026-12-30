package stats

import (
	"net/http"

	"github.com/paulosergioamorim/networking-quic-go/internal/server/tracking"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
	"github.com/paulosergioamorim/networking-quic-go/internal/web"
)

// Routes registers the page about the user's own connection.
func Routes(mux *http.ServeMux, st *store.Store) {
	mux.HandleFunc("GET /stats", func(w http.ResponseWriter, r *http.Request) {
		nav, err := web.SidebarFor(r, st, "stats")
		if err != nil {
			web.ServerError(w, "stats", err)
			return
		}
		page := statsPage{Nav: nav}
		if t := tracking.RequestConn(r); t != nil {
			stats := t.Conn.ConnectionStats()
			page.Conn = &stats
		}
		views.Render(w, "stats.html", page)
	})
}
