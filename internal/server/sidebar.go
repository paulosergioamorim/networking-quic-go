package server

import (
	"net/http"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

// sidebar is what the sidebar of a page shows: the section it is in, and whether
// to link to the admin pages.
type sidebar struct {
	Current string
	Admin   bool
}

func sidebarFor(r *http.Request, st *store.Store, current string) (sidebar, error) {
	admin, err := st.IsAdmin(r.Context(), sessionUserID(r))
	return sidebar{Current: current, Admin: admin}, err
}
