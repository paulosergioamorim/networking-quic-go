package server

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/quic-go/quic-go"
)

type quicConnKey struct{}

// withQUICConn keeps the connection of an HTTP/3 request where handlers can
// read its statistics. It is the http3.Server's ConnContext.
func withQUICConn(ctx context.Context, c *quic.Conn) context.Context {
	return context.WithValue(ctx, quicConnKey{}, c)
}

// statsPage is what stats.html shows. Conn is nil without a QUIC connection.
type statsPage struct{ Conn *quic.ConnectionStats }

func addStatsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /stats", func(w http.ResponseWriter, r *http.Request) {
		var page statsPage
		if c, ok := r.Context().Value(quicConnKey{}).(*quic.Conn); ok {
			stats := c.ConnectionStats()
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
