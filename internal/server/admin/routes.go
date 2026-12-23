package admin

import (
	"cmp"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/paulosergioamorim/networking-quic-go/internal/server/shared"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

// Routes registers the admin pages, hidden from everyone else.
func Routes(mux *http.ServeMux, st *store.Store) {
	admin := http.NewServeMux()
	admin.HandleFunc("GET /admin/{$}", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "admin")
	})
	admin.HandleFunc("GET /admin/stats", adminStats(st))
	admin.HandleFunc("PATCH /admin/songs/{id}", updateSong(st))
	admin.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { shared.NotFound(w) })

	h := requireAdmin(st, admin)
	mux.Handle("/admin/", h)
	// Registered so that ServeMux does not redirect it to "/admin/" for everyone.
	mux.Handle("/admin", h)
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
		for _, t := range shared.ActiveConns(r) {
			row := connRow{Addr: t.Conn.RemoteAddr().String(), Stats: t.Conn.ConnectionStats()}
			var err error
			if row.User, err = username(t.UserID.Load()); err != nil {
				shared.ServerError(w, "admin stats", err)
				return
			}
			rows = append(rows, row)
		}
		slices.SortFunc(rows, func(a, b connRow) int {
			return cmp.Or(cmp.Compare(a.User, b.User), cmp.Compare(a.Addr, b.Addr))
		})
		samples, err := st.ConnSamples(r.Context(), historySize)
		if err != nil {
			shared.ServerError(w, "admin stats", err)
			return
		}
		var history []sampleRow
		for _, s := range samples {
			name, err := username(s.UserID)
			if err != nil {
				shared.ServerError(w, "admin stats", err)
				return
			}
			history = append(history, sampleRow{User: name, Conn: s.ConnID[:min(8, len(s.ConnID))], ConnSample: s})
		}
		nav, err := shared.SidebarFor(r, st, "admin_stats")
		if err != nil {
			shared.ServerError(w, "admin stats", err)
			return
		}
		shared.Render(w, "admin_stats.html", adminStatsPage{Nav: nav, Conns: rows, History: history})
	}
}

// updateSong changes the title and artist of a song. Only the fields present in
// the request change.
func updateSong(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := shared.PathID(r)
		if !ok {
			shared.NotFound(w)
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, "malformed form", http.StatusBadRequest)
			return
		}
		field := func(name string) *string {
			if !r.PostForm.Has(name) {
				return nil
			}
			v := strings.TrimSpace(r.PostForm.Get(name))
			return &v
		}
		title, artist := field("title"), field("artist")
		if title != nil && *title == "" {
			http.Error(w, "title must not be blank", http.StatusUnprocessableEntity)
			return
		}
		err := st.UpdateSong(r.Context(), id, title, artist)
		if errors.Is(err, store.ErrNotFound) {
			shared.NotFound(w)
			return
		}
		if err != nil {
			shared.ServerError(w, "update song", err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
