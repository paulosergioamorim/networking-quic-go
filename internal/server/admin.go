package server

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

func addAdminRoutes(mux *http.ServeMux, st *store.Store) {
	admin := http.NewServeMux()
	admin.HandleFunc("GET /admin/{$}", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "admin")
	})
	admin.HandleFunc("GET /admin/stats", adminStats(st))
	admin.HandleFunc("PATCH /admin/songs/{id}", updateSong(st))
	admin.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { notFound(w) })

	h := requireAdmin(st, admin)
	mux.Handle("/admin/", h)
	// Registered so that ServeMux does not redirect it to "/admin/" for everyone.
	mux.Handle("/admin", h)
}

// updateSong changes the title and artist of a song. Only the fields present in
// the request change.
func updateSong(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(r)
		if !ok {
			notFound(w)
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
			notFound(w)
			return
		}
		if err != nil {
			serverError(w, "update song", err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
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
