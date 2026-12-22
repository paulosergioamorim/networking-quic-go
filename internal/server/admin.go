package server

import (
	"io"
	"net/http"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

func addAdminRoutes(mux *http.ServeMux, st *store.Store) {
	admin := http.NewServeMux()
	admin.HandleFunc("GET /admin/{$}", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "admin")
	})
	admin.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { notFound(w) })

	h := requireAdmin(st, admin)
	mux.Handle("/admin/", h)
	// Registered so that ServeMux does not redirect it to "/admin/" for everyone.
	mux.Handle("/admin", h)
}

// requireAdmin answers 404 to all but admins, so the routes do not reveal
// themselves. It goes inside requireSession, which identifies the user.
func requireAdmin(st *store.Store, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		admin, err := st.IsAdmin(r.Context(), sessionUserID(r))
		if err != nil {
			serverError(w, "admin", err)
			return
		}
		if !admin {
			notFound(w)
			return
		}
		h.ServeHTTP(w, r)
	})
}
