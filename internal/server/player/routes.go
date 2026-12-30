package player

import (
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/playlists"
	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
	"github.com/paulosergioamorim/networking-quic-go/internal/web"
)

// Routes registers what playing needs, whether the song was picked in
// the catalog or in a playlist.
func Routes(mux *http.ServeMux, catalog *songs.Service, mixes *playlists.Service) {
	mux.Handle("GET /player", player(catalog, mixes))
	mux.Handle("GET /songs/{id}/audio", audio(catalog))
}

// player answers ?song={id} with that song of the catalog, and
// ?playlist={id}&position={n} with the track at that position. Either asks for
// the following one when it ends, unless it is the last.
func player(catalog *songs.Service, mixes *playlists.Service) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		var data playerData
		var err error
		if r.URL.Query().Has("playlist") {
			data, err = playlistTrack(r, mixes)
		} else {
			data, err = catalogSong(r, catalog)
		}
		if err != nil {
			return err
		}
		views.Render(w, "player.html", data)
		return nil
	}
}

func audio(catalog *songs.Service) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := web.PathID(r)
		if err != nil {
			return err
		}
		return catalog.WithAudio(r.Context(), id, func(mime string, sum []byte, audio io.ReadSeeker) error {
			w.Header().Set("Content-Type", mime)
			// From the content, not the id, which SQLite may give to another song.
			w.Header().Set("ETag", fmt.Sprintf(`"%x"`, sum))
			http.ServeContent(w, r, "", time.Time{}, audio)
			return nil
		})
	}
}
