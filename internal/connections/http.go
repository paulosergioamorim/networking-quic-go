package connections

import (
	"context"
	"embed"
	"net/http"

	"github.com/quic-go/quic-go"

	"github.com/paulosergioamorim/networking-quic-go/internal/web"
)

//go:embed templates
var templateFS embed.FS

var views = web.NewViews(templateFS)

// statsPage is what stats.html shows. Conn is nil without a QUIC connection.
type statsPage struct {
	Nav  web.Sidebar
	Conn *quic.ConnectionStats
}

// Routes registers the page about the user's own connection.
func Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /stats", showStats)
}

func showStats(w http.ResponseWriter, r *http.Request) {
	page := statsPage{Nav: web.SidebarFor(r, "stats")}
	if t := RequestConn(r); t != nil {
		stats := t.Conn.ConnectionStats()
		page.Conn = &stats
	}
	views.Render(w, "stats.html", page)
}

type registryKey struct{}

// Provide makes reg reachable from every request h serves, over TCP too: an
// admin who has fallen back still sees the QUIC connections.
func (reg *Registry) Provide(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), registryKey{}, reg)))
	})
}

// RequestConn returns the QUIC connection r arrived on, or nil over TCP.
func RequestConn(r *http.Request) *TrackedConn {
	t, _ := r.Context().Value(connKey{}).(*TrackedConn)
	return t
}

// ActiveConns returns the connections of the registry serving r.
func ActiveConns(r *http.Request) []*TrackedConn {
	if reg, ok := r.Context().Value(registryKey{}).(*Registry); ok {
		return reg.List()
	}
	return nil
}
