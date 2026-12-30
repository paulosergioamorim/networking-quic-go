package server

import (
	"context"
	"embed"
	"net/http"

	"github.com/paulosergioamorim/networking-quic-go/internal/accounts"
	"github.com/paulosergioamorim/networking-quic-go/internal/admin"
	"github.com/paulosergioamorim/networking-quic-go/internal/auth"
	"github.com/paulosergioamorim/networking-quic-go/internal/connections"
	"github.com/paulosergioamorim/networking-quic-go/internal/player"
	"github.com/paulosergioamorim/networking-quic-go/internal/playlists"
	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
	"github.com/paulosergioamorim/networking-quic-go/internal/uploads"
	"github.com/paulosergioamorim/networking-quic-go/internal/web"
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

	users := accounts.NewService(st.DB(), cfg.hashParams)
	catalog := songs.NewService(st.DB(), playlists.ForgetSong)
	mixes := playlists.NewService(st.DB())

	public := http.NewServeMux()
	protected := http.NewServeMux()

	public.Handle("GET /static/", http.FileServerFS(staticFS))
	public.Handle("/", accounts.RequireSession(users, protected))

	accounts.PublicRoutes(public, users)
	songs.Routes(protected, catalog, playlistChoices(mixes))
	player.Routes(protected, player.NewService(catalog, mixes))
	uploads.Routes(protected, uploads.NewService(catalog, cfg.quota), cfg.maxUpload)
	playlists.Routes(protected, mixes)
	connections.Routes(protected)
	accounts.Routes(protected, users)
	admin.Routes(protected, admin.NewService(users, catalog, connections.NewService(st.DB())))
	// Matches whatever no other pattern does, in place of ServeMux's plain-text 404.
	protected.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { web.NotFound(w) })
	return public
}

// playlistChoices lends the catalog the playlists it cannot import.
func playlistChoices(mixes *playlists.Service) songs.PlaylistsFunc {
	return func(ctx context.Context, userID int64) ([]songs.PlaylistChoice, error) {
		lists, err := mixes.List(ctx, userID)
		var choices []songs.PlaylistChoice
		for _, p := range lists {
			choices = append(choices, songs.PlaylistChoice{ID: p.ID, Name: p.Name})
		}
		return choices, err
	}
}
