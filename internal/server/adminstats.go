package server

import (
	"cmp"
	"net/http"
	"slices"

	"github.com/quic-go/quic-go"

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
	Nav     sidebar
	Conns   []connRow
	History []sampleRow
}

func adminStats(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		names := map[int64]string{0: ""} // no user yet
		username := func(id int64) (string, error) {
			if name, ok := names[id]; ok {
				return name, nil
			}
			name, err := st.Username(r.Context(), id)
			names[id] = name
			return name, err
		}
		var rows []connRow
		for _, t := range activeConns(r) {
			row := connRow{Addr: t.conn.RemoteAddr().String(), Stats: t.conn.ConnectionStats()}
			var err error
			if row.User, err = username(t.userID.Load()); err != nil {
				serverError(w, "admin stats", err)
				return
			}
			rows = append(rows, row)
		}
		slices.SortFunc(rows, func(a, b connRow) int {
			return cmp.Or(cmp.Compare(a.User, b.User), cmp.Compare(a.Addr, b.Addr))
		})
		samples, err := st.ConnSamples(r.Context(), historySize)
		if err != nil {
			serverError(w, "admin stats", err)
			return
		}
		var history []sampleRow
		for _, s := range samples {
			name, err := username(s.UserID)
			if err != nil {
				serverError(w, "admin stats", err)
				return
			}
			history = append(history, sampleRow{User: name, Conn: s.ConnID[:min(8, len(s.ConnID))], ConnSample: s})
		}
		nav, err := sidebarFor(r, st, "admin_stats")
		if err != nil {
			serverError(w, "admin stats", err)
			return
		}
		render(w, "admin_stats.html", adminStatsPage{Nav: nav, Conns: rows, History: history})
	}
}
