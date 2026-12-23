package admin

import (
	"net/http"

	"github.com/paulosergioamorim/networking-quic-go/internal/server/shared"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

// requireAdmin answers 404 to all but admins, so the routes do not reveal
// themselves. It goes inside RequireSession, which identifies the user.
func requireAdmin(st *store.Store, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		admin, err := st.IsAdmin(r.Context(), shared.UserID(r))
		if err != nil {
			shared.ServerError(w, "admin", err)
			return
		}
		if !admin {
			shared.NotFound(w)
			return
		}
		h.ServeHTTP(w, r)
	})
}
