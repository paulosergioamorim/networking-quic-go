package admin

import (
	"github.com/quic-go/quic-go"

	"github.com/paulosergioamorim/networking-quic-go/internal/server/shared"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

// connRow is one line of admin_stats.html. User is empty before a login.
type connRow struct {
	User, Addr string
	Stats      quic.ConnectionStats
}

// historySize is how many samples the history table shows.
const historySize = 50

// sampleRow is one line of the history in admin_stats.html. Conn is the start of
// the connection's id, enough to tell the rows of one from another's.
type sampleRow struct {
	User, Conn string
	store.ConnSample
}

// adminStatsPage is what admin_stats.html shows.
type adminStatsPage struct {
	Nav     shared.Sidebar
	Conns   []connRow
	History []sampleRow
}
