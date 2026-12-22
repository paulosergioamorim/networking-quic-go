package server

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

// addPlayerRoutes registers what playing needs, whether the song was picked in
// the catalog or in a playlist.
func addPlayerRoutes(mux *http.ServeMux, st *store.Store) {
	mux.HandleFunc("GET /player/{id}", player(st))
	mux.HandleFunc("GET /playlists/{id}/player/{position}", playlistPlayer(st))
	mux.HandleFunc("GET /songs/{id}/audio", audio(st))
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

// playlistPlayer is the player of the track at {position}, which asks for the
// following position when the track ends, unless it is the last.
func playlistPlayer(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(r)
		position, err := strconv.Atoi(r.PathValue("position"))
		if !ok || err != nil {
			notFound(w)
			return
		}
		songs, err := st.PlaylistSongs(r.Context(), sessionUserID(r), id)
		if errors.Is(err, store.ErrNotFound) || (err == nil && (position < 0 || position >= len(songs))) {
			notFound(w)
			return
		}
		if err != nil {
			serverError(w, "playlist player", err)
			return
		}
		var next string
		if position+1 < len(songs) {
			next = fmt.Sprintf("/playlists/%d/player/%d", id, position+1)
		}
		render(w, "player.html", playerData{Song: songs[position], Next: next})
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
