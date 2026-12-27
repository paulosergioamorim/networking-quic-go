package player

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/paulosergioamorim/networking-quic-go/internal/server/catalog"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/shared"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

// playerData is what player.html shows.
type playerData struct {
	store.Song
	Next string // path of the player to swap in when this song ends, if any
}

// catalogSong is the song the query names, followed by the next one in the order
// the catalog was listed in, or by the first. A malformed id is not found.
func catalogSong(r *http.Request, st *store.Store) (playerData, error) {
	id, err := strconv.ParseInt(r.URL.Query().Get("song"), 10, 64)
	if err != nil {
		return playerData{}, store.ErrNotFound
	}
	song, err := st.Song(r.Context(), id)
	if err != nil {
		return playerData{}, err
	}
	sort := catalog.SortOf(r)
	next, err := st.SongsPage(r.Context(), sort, &song, 1)
	if err == nil && len(next) == 0 {
		next, err = st.SongsPage(r.Context(), sort, nil, 1)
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
	songs, _, err := st.PlaylistPage(r.Context(), shared.UserID(r), id, position-1, 2)
	if err != nil {
		return playerData{}, err
	}
	if len(songs) == 0 {
		return playerData{}, store.ErrNotFound
	}
	data := playerData{Song: songs[0]}
	if len(songs) > 1 {
		data.Next = fmt.Sprintf("/player?playlist=%d&position=%d", id, position+1)
	}
	return data, nil
}
