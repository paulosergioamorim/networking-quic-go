package server

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

// addPlayerRoutes registers what playing needs, whether the song was picked in
// the catalog or in a playlist.
func addPlayerRoutes(mux *http.ServeMux, st *store.Store) {
	mux.HandleFunc("GET /player", player(st))
	mux.HandleFunc("GET /songs/{id}/audio", audio(st))
}

// playerData is what player.html shows.
type playerData struct {
	store.Song
	Next string // path of the player to swap in when this song ends, if any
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
			notFound(w)
			return
		}
		if err != nil {
			serverError(w, "player", err)
			return
		}
		render(w, "player.html", data)
	}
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
	songs, err := st.PlaylistSongs(r.Context(), sessionUserID(r), id)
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
