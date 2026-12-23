package server

import (
	"embed"
	"net/http"

	"github.com/paulosergioamorim/networking-quic-go/internal/auth"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/admin"
	authweb "github.com/paulosergioamorim/networking-quic-go/internal/server/auth"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/catalog"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/player"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/playlists"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/shared"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/stats"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/upload"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

// static holds htmx 2.0.11 (htmx.org on npm) and SortableJS 1.15.7 (sortablejs),
// vendored so the pages need no CDN.
//
//go:embed static
var staticFS embed.FS

// DefaultMaxUpload is the largest upload request accepted unless WithMaxUpload
// says otherwise.
const DefaultMaxUpload = 20 << 20

// DefaultQuota is how many bytes of audio each user may upload unless WithQuota
// says otherwise.
const DefaultQuota = 500 << 20

type handlerConfig struct {
	hashParams auth.Params
	maxUpload  int64
	quota      int64
}

// Option changes a default of New.
type Option func(*handlerConfig)

// WithHashParams sets the argon2id cost of new and rehashed passwords.
func WithHashParams(p auth.Params) Option {
	return func(c *handlerConfig) { c.hashParams = p }
}

// WithMaxUpload sets the largest upload request accepted, in bytes. It counts
// the whole body, so the file may be a few hundred bytes short of it.
func WithMaxUpload(n int64) Option {
	return func(c *handlerConfig) { c.maxUpload = n }
}

// WithQuota sets how many bytes of audio each user may upload.
func WithQuota(n int64) Option {
	return func(c *handlerConfig) { c.quota = n }
}

func New(st *store.Store, opts ...Option) http.Handler {
	cfg := handlerConfig{hashParams: auth.DefaultParams, maxUpload: DefaultMaxUpload, quota: DefaultQuota}
	for _, opt := range opts {
		opt(&cfg)
	}

	public := http.NewServeMux()
	protected := http.NewServeMux()

	public.Handle("GET /static/", http.FileServerFS(staticFS))
	public.Handle("/", authweb.RequireSession(st, protected))

	authweb.Routes(public, st, cfg.hashParams)
	catalog.Routes(protected, st)
	player.Routes(protected, st)
	upload.Routes(protected, st, cfg.maxUpload, cfg.quota)
	playlists.Routes(protected, st)
	stats.Routes(protected, st)
	authweb.SessionRoutes(protected, st)
	admin.Routes(protected, st)
	// Matches whatever no other pattern does, in place of ServeMux's plain-text 404.
	protected.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { shared.NotFound(w) })
	return public
}
