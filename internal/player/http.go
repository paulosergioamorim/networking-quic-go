package player

import (
	"embed"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/apperr"
	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
	"github.com/paulosergioamorim/networking-quic-go/internal/web"
)

//go:embed templates
var templateFS embed.FS

var views = web.NewViews(templateFS)

// playerData is what player.html shows.
type playerData struct {
	songs.Song
	Next string // path of the player to swap in when this song ends, if any
}

// Routes registers what playing needs, whether the song was picked in
// the catalog or in a playlist.
func Routes(mux *http.ServeMux, svc *Service) {
	mux.Handle("GET /player", player(svc))
	mux.Handle("GET /songs/{id}/audio", audio(svc))
}

// player answers ?song={id} with that song of the catalog, and
// ?playlist={id}&position={n} with the track at that position. Either asks for
// the following one when it ends, unless it is the last of a playlist.
func player(svc *Service) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		find := catalogSong
		if r.URL.Query().Has("playlist") {
			find = playlistTrack
		}
		data, err := find(r, svc)
		if err != nil {
			return err
		}
		views.Render(w, "player.html", data)
		return nil
	}
}

// catalogSong is the song the query names. A malformed id is not found.
func catalogSong(r *http.Request, svc *Service) (playerData, error) {
	id, err := strconv.ParseInt(r.URL.Query().Get("song"), 10, 64)
	if err != nil {
		return playerData{}, apperr.ErrNotFound
	}
	sort := songs.ParseSort(r.URL.Query().Get("sort"))
	song, next, err := svc.CatalogSong(r.Context(), id, sort)
	if err != nil {
		return playerData{}, err
	}
	return playerData{Song: song, Next: fmt.Sprintf("/player?song=%d&sort=%s", next.ID, sort)}, nil
}

// playlistTrack is the track the query names, in a playlist of the user. A
// malformed query is not found.
func playlistTrack(r *http.Request, svc *Service) (playerData, error) {
	id, idErr := strconv.ParseInt(r.URL.Query().Get("playlist"), 10, 64)
	position, positionErr := strconv.Atoi(r.URL.Query().Get("position"))
	if idErr != nil || positionErr != nil {
		return playerData{}, apperr.ErrNotFound
	}
	song, last, err := svc.PlaylistTrack(r.Context(), web.UserID(r), id, position)
	if err != nil {
		return playerData{}, err
	}
	data := playerData{Song: song}
	if !last {
		data.Next = fmt.Sprintf("/player?playlist=%d&position=%d", id, position+1)
	}
	return data, nil
}

func audio(svc *Service) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := web.PathID(r)
		if err != nil {
			return err
		}
		return svc.catalog.WithAudio(r.Context(), id, func(mime string, sum []byte, audio io.ReadSeeker) error {
			w.Header().Set("Content-Type", mime)
			// From the content, not the id, which SQLite may give to another song.
			w.Header().Set("ETag", fmt.Sprintf(`"%x"`, sum))
			http.ServeContent(w, r, "", time.Time{}, audio)
			return nil
		})
	}
}
