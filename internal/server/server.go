package server

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/auth"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

//go:embed templates
var templateFS embed.FS

// static holds htmx 2.0.11 (htmx.org on npm), vendored so the page needs no CDN.
//
//go:embed static
var staticFS embed.FS

var templates = template.Must(template.New("").Funcs(template.FuncMap{
	"duration": formatDuration,
	"inc":      func(i int) int { return i + 1 },
}).ParseFS(templateFS, "templates/*.html"))

func New(st *store.Store) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.FileServerFS(staticFS))
	mux.HandleFunc("GET /login", func(w http.ResponseWriter, r *http.Request) {
		render(w, "login.html", nil)
	})
	hasher := auth.NewHasher(auth.DefaultParams, auth.NewSemaphore(maxConcurrentHashes))
	mux.HandleFunc("POST /register", register(st, hasher))
	mux.HandleFunc("POST /login", login(st, hasher))

	protected := http.NewServeMux()
	mux.Handle("/", requireSession(st, protected))
	// Matches whatever no other pattern does, in place of ServeMux's plain-text 404.
	protected.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { notFound(w) })
	protected.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		songs, err := st.Songs(r.Context())
		if err != nil {
			serverError(w, "list songs", err)
			return
		}
		render(w, "catalog.html", songs)
	})
	protected.HandleFunc("GET /player/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(r)
		if !ok {
			notFound(w)
			return
		}
		song, err := st.Song(r.Context(), id)
		if errors.Is(err, store.ErrNotFound) {
			notFound(w)
			return
		}
		if err != nil {
			serverError(w, "player", err)
			return
		}
		render(w, "player.html", song)
	})
	protected.HandleFunc("GET /songs/{id}/audio", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(r)
		if !ok {
			notFound(w)
			return
		}
		err := st.WithAudio(r.Context(), id, func(mime string, audio io.ReadSeeker) error {
			w.Header().Set("Content-Type", mime)
			http.ServeContent(w, r, "", time.Time{}, audio)
			return nil
		})
		if errors.Is(err, store.ErrNotFound) {
			notFound(w)
			return
		}
		if err != nil {
			serverError(w, "serve audio", err)
		}
	})
	return mux
}

// render executes the named template into a buffer first, so a failing
// template yields a clean 500 instead of a half-written page.
func render(w http.ResponseWriter, name string, data any) {
	renderStatus(w, http.StatusOK, name, data)
}

func renderStatus(w http.ResponseWriter, code int, name string, data any) {
	var buf bytes.Buffer
	if err := templates.ExecuteTemplate(&buf, name, data); err != nil {
		serverError(w, "render "+name, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	buf.WriteTo(w)
}

func notFound(w http.ResponseWriter) {
	renderStatus(w, http.StatusNotFound, "notfound.html", nil)
}

// pathID parses the {id} path wildcard as a song id.
func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil
}

func serverError(w http.ResponseWriter, msg string, err error) {
	slog.Error(msg, "err", err)
	http.Error(w, "internal error", http.StatusInternalServerError)
}

// formatDuration renders d as m:ss, truncating partial seconds.
func formatDuration(d time.Duration) string {
	secs := int(d / time.Second)
	return fmt.Sprintf("%d:%02d", secs/60, secs%60)
}
