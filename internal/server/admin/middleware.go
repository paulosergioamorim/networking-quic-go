package admin

import (
	"net/http"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
	"github.com/paulosergioamorim/networking-quic-go/internal/web"
)

// requireAdmin answers 404 to all but admins, so the routes do not reveal
// themselves. It goes inside RequireSession, which identifies the user.
func requireAdmin(st *store.Store, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		admin, err := st.IsAdmin(r.Context(), web.UserID(r))
		if err != nil {
			web.ServerError(w, "admin", err)
			return
		}
		if !admin {
			web.NotFound(w)
			return
		}
		h.ServeHTTP(w, r)
	})
}
