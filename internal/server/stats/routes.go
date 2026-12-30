package stats

import (
	"net/http"

	"github.com/paulosergioamorim/networking-quic-go/internal/server/tracking"
	"github.com/paulosergioamorim/networking-quic-go/internal/web"
)

// Routes registers the page about the user's own connection.
func Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /stats", func(w http.ResponseWriter, r *http.Request) {
		page := statsPage{Nav: web.SidebarFor(r, "stats")}
		if t := tracking.RequestConn(r); t != nil {
			stats := t.Conn.ConnectionStats()
			page.Conn = &stats
		}
		views.Render(w, "stats.html", page)
	})
}
