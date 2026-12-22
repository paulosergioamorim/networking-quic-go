package server

import (
	"fmt"
	"net/http"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

// statsPage is what stats.html shows. Conn is nil without a QUIC connection.
type statsPage struct {
	Nav  sidebar
	Conn *quic.ConnectionStats
}

func addStatsRoutes(mux *http.ServeMux, st *store.Store) {
	mux.HandleFunc("GET /stats", func(w http.ResponseWriter, r *http.Request) {
		nav, err := sidebarFor(r, st, "stats")
		if err != nil {
			serverError(w, "stats", err)
			return
		}
		page := statsPage{Nav: nav}
		if t := requestConn(r); t != nil {
			stats := t.conn.ConnectionStats()
			page.Conn = &stats
		}
		render(w, "stats.html", page)
	})
}

// formatMillis renders d in milliseconds, to the hundredth: round trips on a
// local network take less than one.
func formatMillis(d time.Duration) string {
	return fmt.Sprintf("%.2f ms", float64(d)/float64(time.Millisecond))
}
