package player

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"

	"github.com/paulosergioamorim/networking-quic-go/internal/server/shared"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

// playerData is what player.html shows.
type playerData struct {
	store.Song
	Next string // path of the player to swap in when this song ends, if any
}

// catalogSong is the song the query names, followed by the next one in the order
// the catalog lists them. A malformed id is not found.
func catalogSong(r *http.Request, st *store.Store) (playerData, error) {
	id, err := strconv.ParseInt(r.URL.Query().Get("song"), 10, 64)
	if err != nil {
		return playerData{}, store.ErrNotFound
	}
	songs, err := st.Songs(r.Context())
	if err != nil {
		return playerData{}, err
	}
	i := slices.IndexFunc(songs, func(s store.Song) bool { return s.ID == id })
	if i < 0 {
		return playerData{}, store.ErrNotFound
	}
	data := playerData{Song: songs[i]}
	if i+1 < len(songs) {
		data.Next = fmt.Sprintf("/player?song=%d", songs[i+1].ID)
	} else {
		data.Next = fmt.Sprintf("/player?song=%d", songs[0].ID)
	}
	return data, nil
}

// playlistTrack is the track the query names, in a playlist of the user. A
// malformed query is not found.
func playlistTrack(r *http.Request, st *store.Store) (playerData, error) {
	id, idErr := strconv.ParseInt(r.URL.Query().Get("playlist"), 10, 64)
	position, positionErr := strconv.Atoi(r.URL.Query().Get("position"))
	if idErr != nil || positionErr != nil {
		return playerData{}, store.ErrNotFound
	}
	songs, err := st.PlaylistSongs(r.Context(), shared.UserID(r), id)
	if err != nil {
		return playerData{}, err
	}
	if position < 0 || position >= len(songs) {
		return playerData{}, store.ErrNotFound
	}
	data := playerData{Song: songs[position]}
	if position+1 < len(songs) {
		data.Next = fmt.Sprintf("/player?playlist=%d&position=%d", id, position+1)
	}
	return data, nil
}
