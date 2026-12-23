package server

import (
	"embed"
	"net/http"

	"github.com/paulosergioamorim/networking-quic-go/internal/auth"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

// static holds htmx 2.0.11 (htmx.org on npm) and SortableJS 1.15.7 (sortablejs),
// vendored so the pages need no CDN.
//
//go:embed static
var staticFS embed.FS

type config struct{ hashParams auth.Params }

// Option changes a default of New.
type Option func(*config)

// WithHashParams sets the argon2id cost of new and rehashed passwords.
func WithHashParams(p auth.Params) Option {
	return func(c *config) { c.hashParams = p }
}

func New(st *store.Store, opts ...Option) http.Handler {
	cfg := config{hashParams: auth.DefaultParams}
	for _, opt := range opts {
		opt(&cfg)
	}

	public := http.NewServeMux()
	protected := http.NewServeMux()

	public.Handle("GET /static/", http.FileServerFS(staticFS))
	public.Handle("/", requireSession(st, protected))

	addAuthRoutes(public, st, cfg.hashParams)
	addCatalogRoutes(protected, st)
	addPlayerRoutes(protected, st)
	addUploadRoutes(protected, st)
	addPlaylistRoutes(protected, st)
	addStatsRoutes(protected, st)
	addLogoutRoute(protected, st)
	addAdminRoutes(protected, st)
	// Matches whatever no other pattern does, in place of ServeMux's plain-text 404.
	protected.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { notFound(w) })
	return public
}
