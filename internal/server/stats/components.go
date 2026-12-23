package stats

import (
	"github.com/quic-go/quic-go"

	"github.com/paulosergioamorim/networking-quic-go/internal/server/shared"
)

// statsPage is what stats.html shows. Conn is nil without a QUIC connection.
type statsPage struct {
	Nav  shared.Sidebar
	Conn *quic.ConnectionStats
}
