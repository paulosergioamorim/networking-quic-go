package admin

import (
	"embed"
	"errors"
	"net/http"

	"github.com/paulosergioamorim/networking-quic-go/internal/connections"
	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
	"github.com/paulosergioamorim/networking-quic-go/internal/web"
)

//go:embed templates
var templateFS embed.FS

var views = web.NewViews(templateFS)

// statsPage is what admin_stats.html shows.
type statsPage struct {
	Nav web.Sidebar
	Report
}

// Routes registers the admin pages, hidden from everyone else.
func Routes(mux *http.ServeMux, svc *Service) {
	admin := http.NewServeMux()
	admin.Handle("GET /admin/stats", showStats(svc))
	admin.Handle("PATCH /admin/songs/{id}", updateSong(svc))
	admin.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { web.NotFound(w) })

	h := requireAdmin(admin)
	mux.Handle("/admin/", h)
	// Registered so that ServeMux does not redirect it to "/admin/" for everyone.
	mux.Handle("/admin", h)
}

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

func showStats(svc *Service) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		report, err := svc.Report(r.Context(), connections.ActiveConns(r))
		if err != nil {
			return err
		}
		views.Render(w, "admin_stats.html", statsPage{Nav: web.SidebarFor(r, "admin_stats"), Report: report})
		return nil
	}
}

// updateSong changes the title and artist of a song. Only the fields present in
// the request change.
func updateSong(svc *Service) web.HandlerFunc {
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
			v := r.PostForm.Get(name)
			return &v
		}
		err = svc.catalog.Update(r.Context(), id, field("title"), field("artist"))
		if errors.Is(err, songs.ErrBlankTitle) {
			http.Error(w, "title must not be blank", http.StatusUnprocessableEntity)
			return nil
		}
		if err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
}
