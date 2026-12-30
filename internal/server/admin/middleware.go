package admin

import (
	"net/http"

	"github.com/paulosergioamorim/networking-quic-go/internal/web"
)

// requireAdmin answers 404 to all but admins, so the routes do not reveal
// themselves. It goes inside RequireSession, which identifies the user.
func requireAdmin(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !web.RequestUser(r).Admin {
			web.NotFound(w)
			return
		}
		h.ServeHTTP(w, r)
	})
}
