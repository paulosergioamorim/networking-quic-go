package player

import (
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
	"github.com/paulosergioamorim/networking-quic-go/internal/web"
)

// Routes registers what playing needs, whether the song was picked in
// the catalog or in a playlist.
func Routes(mux *http.ServeMux, st *store.Store) {
	mux.Handle("GET /player", player(st))
	mux.Handle("GET /songs/{id}/audio", audio(st))
}

// player answers ?song={id} with that song of the catalog, and
// ?playlist={id}&position={n} with the track at that position. Either asks for
// the following one when it ends, unless it is the last.
func player(st *store.Store) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		var data playerData
		var err error
		if r.URL.Query().Has("playlist") {
			data, err = playlistTrack(r, st)
		} else {
			data, err = catalogSong(r, st)
		}
		if err != nil {
			return err
		}
		views.Render(w, "player.html", data)
		return nil
	}
}

func audio(st *store.Store) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := web.PathID(r)
		if err != nil {
			return err
		}
		return st.WithAudio(r.Context(), id, func(mime string, sum []byte, audio io.ReadSeeker) error {
			w.Header().Set("Content-Type", mime)
			// From the content, not the id, which SQLite may give to another song.
			w.Header().Set("ETag", fmt.Sprintf(`"%x"`, sum))
			http.ServeContent(w, r, "", time.Time{}, audio)
			return nil
		})
	}
}
