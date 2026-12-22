package server

import (
	"embed"
	"net/http"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

// static holds htmx 2.0.11 (htmx.org on npm), vendored so the page needs no CDN.
//
//go:embed static
var staticFS embed.FS

func New(st *store.Store) http.Handler {
	public := http.NewServeMux()
	protected := http.NewServeMux()

	public.Handle("GET /static/", http.FileServerFS(staticFS))
	public.Handle("/", requireSession(st, protected))

	addAuthRoutes(public, st)
	addCatalogRoutes(protected, st)
	// Matches whatever no other pattern does, in place of ServeMux's plain-text 404.
	protected.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { notFound(w) })
	return public
}
