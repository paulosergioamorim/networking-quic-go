package server

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

func addCatalogRoutes(mux *http.ServeMux, st *store.Store) {
	mux.HandleFunc("GET /{$}", catalog(st))
	mux.HandleFunc("GET /player/{id}", player(st))
	mux.HandleFunc("GET /songs/{id}/audio", audio(st))
}

// catalogPage is what catalog.html shows.
type catalogPage struct {
	Songs     []store.Song
	Playlists []store.Playlist // of the user, to add songs to
	Admin     bool             // may edit titles and artists
}

func catalog(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		songs, err := st.Songs(r.Context())
		if err != nil {
			serverError(w, "list songs", err)
			return
		}
		playlists, err := st.Playlists(r.Context(), sessionUserID(r))
		if err != nil {
			serverError(w, "list playlists", err)
			return
		}
		admin, err := st.IsAdmin(r.Context(), sessionUserID(r))
		if err != nil {
			serverError(w, "catalog", err)
			return
		}
		render(w, "catalog.html", catalogPage{Songs: songs, Playlists: playlists, Admin: admin})
	}
}

// playerData is what player.html shows.
type playerData struct {
	store.Song
	Next string // path of the player to swap in when this song ends, if any
}

func player(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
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
		render(w, "player.html", playerData{Song: song})
	}
}

func audio(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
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
	}
}

// pathID parses the {id} path wildcard, a row id.
func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil
}
