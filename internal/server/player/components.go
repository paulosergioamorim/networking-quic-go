package player

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
	"github.com/paulosergioamorim/networking-quic-go/internal/web"
)

// playerData is what player.html shows.
type playerData struct {
	songs.Song
	Next string // path of the player to swap in when this song ends, if any
}

// catalogSong is the song the query names, followed by the next one in the order
// the catalog was listed in, or by the first. A malformed id is not found.
func catalogSong(r *http.Request, catalog *songs.Service) (playerData, error) {
	id, err := strconv.ParseInt(r.URL.Query().Get("song"), 10, 64)
	if err != nil {
		return playerData{}, store.ErrNotFound
	}
	song, err := catalog.Get(r.Context(), id)
	if err != nil {
		return playerData{}, err
	}
	sort := songs.ParseSort(r.URL.Query().Get("sort"))
	next, err := catalog.Page(r.Context(), sort, &song, 1)
	if err == nil && len(next) == 0 {
		next, err = catalog.Page(r.Context(), sort, nil, 1)
	}
	if err != nil {
		return playerData{}, err
	}
	data := playerData{Song: song}
	if len(next) > 0 {
		data.Next = fmt.Sprintf("/player?song=%d&sort=%s", next[0].ID, sort)
	}
	return data, nil
}

// playlistTrack is the track the query names, in a playlist of the user. A
// malformed query is not found.
func playlistTrack(r *http.Request, st *store.Store) (playerData, error) {
	id, idErr := strconv.ParseInt(r.URL.Query().Get("playlist"), 10, 64)
	position, positionErr := strconv.Atoi(r.URL.Query().Get("position"))
	if idErr != nil || positionErr != nil || position < 0 {
		return playerData{}, store.ErrNotFound
	}
	// The track and the one after it.
	tracks, _, err := st.PlaylistPage(r.Context(), web.UserID(r), id, position-1, 2)
	if err != nil {
		return playerData{}, err
	}
	if len(tracks) == 0 {
		return playerData{}, store.ErrNotFound
	}
	data := playerData{Song: tracks[0]}
	if len(tracks) > 1 {
		data.Next = fmt.Sprintf("/player?playlist=%d&position=%d", id, position+1)
	}
	return data, nil
}
