package player

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/server/shared"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

// Routes registers what playing needs, whether the song was picked in
// the catalog or in a playlist.
func Routes(mux *http.ServeMux, st *store.Store) {
	mux.HandleFunc("GET /player", player(st))
	mux.HandleFunc("GET /songs/{id}/audio", audio(st))
}

// player answers ?song={id} with that song of the catalog, and
// ?playlist={id}&position={n} with the track at that position. Either asks for
// the following one when it ends, unless it is the last.
func player(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var data playerData
		var err error
		if r.URL.Query().Has("playlist") {
			data, err = playlistTrack(r, st)
		} else {
			data, err = catalogSong(r, st)
		}
		if errors.Is(err, store.ErrNotFound) {
			shared.NotFound(w)
			return
		}
		if err != nil {
			shared.ServerError(w, "player", err)
			return
		}
		views.Render(w, "player.html", data)
	}
}

func audio(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := shared.PathID(r)
		if !ok {
			shared.NotFound(w)
			return
		}
		err := st.WithAudio(r.Context(), id, func(mime string, sum []byte, audio io.ReadSeeker) error {
			w.Header().Set("Content-Type", mime)
			// From the content, not the id, which SQLite may give to another song.
			w.Header().Set("ETag", fmt.Sprintf(`"%x"`, sum))
			http.ServeContent(w, r, "", time.Time{}, audio)
			return nil
		})
		if errors.Is(err, store.ErrNotFound) {
			shared.NotFound(w)
			return
		}
		if err != nil {
			shared.ServerError(w, "serve audio", err)
		}
	}
}
