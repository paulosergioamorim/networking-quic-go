package admin

import (
	"cmp"
	"net/http"
	"slices"
	"strings"

	"github.com/paulosergioamorim/networking-quic-go/internal/accounts"
	"github.com/paulosergioamorim/networking-quic-go/internal/connections"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
	"github.com/paulosergioamorim/networking-quic-go/internal/web"
)

// Routes registers the admin pages, hidden from everyone else.
func Routes(mux *http.ServeMux, st *store.Store, users *accounts.Service, history *connections.Service) {
	admin := http.NewServeMux()
	admin.Handle("GET /admin/stats", adminStats(users, history))
	admin.Handle("PATCH /admin/songs/{id}", updateSong(st))
	admin.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { web.NotFound(w) })

	h := requireAdmin(admin)
	mux.Handle("/admin/", h)
	// Registered so that ServeMux does not redirect it to "/admin/" for everyone.
	mux.Handle("/admin", h)
}

func adminStats(users *accounts.Service, history *connections.Service) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		names := map[int64]string{0: ""} // no user yet
		username := func(id int64) (string, error) {
			if name, ok := names[id]; ok {
				return name, nil
			}
			name, err := users.Username(r.Context(), id)
			names[id] = name
			return name, err
		}
		var rows []connRow
		for _, t := range connections.ActiveConns(r) {
			row := connRow{Addr: t.Conn.RemoteAddr().String(), Stats: t.Conn.ConnectionStats()}
			var err error
			if row.User, err = username(t.UserID.Load()); err != nil {
				return err
			}
			rows = append(rows, row)
		}
		slices.SortFunc(rows, func(a, b connRow) int {
			return cmp.Or(cmp.Compare(a.User, b.User), cmp.Compare(a.Addr, b.Addr))
		})
		samples, err := history.Samples(r.Context(), historySize)
		if err != nil {
			return err
		}
		var sampled []sampleRow
		for _, s := range samples {
			name, err := username(s.UserID)
			if err != nil {
				return err
			}
			sampled = append(sampled, sampleRow{User: name, Conn: s.ConnID[:min(8, len(s.ConnID))], Sample: s})
		}
		views.Render(w, "admin_stats.html", adminStatsPage{Nav: web.SidebarFor(r, "admin_stats"), Conns: rows, History: sampled})
		return nil
	}
}

// updateSong changes the title and artist of a song. Only the fields present in
// the request change.
func updateSong(st *store.Store) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := web.PathID(r)
		if err != nil {
			return err
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, "malformed form", http.StatusBadRequest)
			return nil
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
			return nil
		}
		if err := st.UpdateSong(r.Context(), id, title, artist); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
}
