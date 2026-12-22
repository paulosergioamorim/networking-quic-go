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

func adminStats(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var rows []connRow
		for _, t := range activeConns(r) {
			row := connRow{Addr: t.conn.RemoteAddr().String(), Stats: t.conn.ConnectionStats()}
			if id := t.userID.Load(); id != 0 {
				name, err := st.Username(r.Context(), id)
				if err != nil {
					serverError(w, "admin stats", err)
					return
				}
				row.User = name
			}
			rows = append(rows, row)
		}
		slices.SortFunc(rows, func(a, b connRow) int {
			return cmp.Or(cmp.Compare(a.User, b.User), cmp.Compare(a.Addr, b.Addr))
		})
		render(w, "admin_stats.html", rows)
	}
}
