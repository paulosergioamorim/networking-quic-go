package playlists

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/paulosergioamorim/networking-quic-go/internal/apperr"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
	"github.com/paulosergioamorim/networking-quic-go/internal/web"
)

// Routes registers the playlist pages and what changes them.
func Routes(mux *http.ServeMux, st *store.Store) {
	mux.Handle("GET /playlists", listPlaylists(st))
	mux.Handle("POST /playlists", createPlaylist(st))
	mux.Handle("GET /playlists/{id}", showPlaylist(st))
	mux.Handle("GET /playlists/{id}/tracks", moreTracks(st))
	mux.Handle("PUT /playlists/{id}", renamePlaylist(st))
	mux.Handle("DELETE /playlists/{id}", deletePlaylist(st))
	mux.Handle("DELETE /playlists/{id}/tracks/{position}", removeTrack(st))
	mux.Handle("POST /playlists/{id}/tracks/{position}/move", moveTrack(st))
	mux.Handle("POST /songs/{id}/playlists", addToPlaylist(st))
}

// playlistName reads the name field of a playlist form.
func playlistName(r *http.Request) string {
	return strings.TrimSpace(r.PostFormValue("name"))
}

// trackPosition parses the position s. A malformed one is that of no track, hence
// apperr.ErrNotFound.
func trackPosition(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("position %q: %w", s, apperr.ErrNotFound)
	}
	return n, nil
}

func listPlaylists(st *store.Store) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		return renderPlaylists(w, r, st, http.StatusOK, "")
	}
}

func createPlaylist(st *store.Store) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		name := playlistName(r)
		if name == "" {
			return renderPlaylists(w, r, st, http.StatusUnprocessableEntity, unnamedPlaylist)
		}
		if _, err := st.CreatePlaylist(r.Context(), web.UserID(r), name); err != nil {
			return err
		}
		http.Redirect(w, r, "/playlists", http.StatusSeeOther)
		return nil
	}
}

func showPlaylist(st *store.Store) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := web.PathID(r)
		if err != nil {
			return err
		}
		return renderPlaylist(w, r, st, id, pageSize, http.StatusOK, "")
	}
}

// moreTracks answers with the rows that follow position ?after.
func moreTracks(st *store.Store) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := web.PathID(r)
		if err != nil {
			return err
		}
		after, err := trackPosition(r.URL.Query().Get("after"))
		if err != nil {
			return err
		}
		page := playlistPage{ID: id}
		if err := page.tracksAfter(r, st, after, pageSize); err != nil {
			return err
		}
		views.Render(w, "track-rows", page)
		return nil
	}
}

func renamePlaylist(st *store.Store) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := web.PathID(r)
		if err != nil {
			return err
		}
		name := playlistName(r)
		if name == "" {
			// Someone else's playlist is still a 404 here.
			return renderPlaylist(w, r, st, id, shownTracks(r, 0), http.StatusUnprocessableEntity, unnamedPlaylist)
		}
		if err := st.RenamePlaylist(r.Context(), web.UserID(r), id, name); err != nil {
			return err
		}
		return renderPlaylist(w, r, st, id, shownTracks(r, 0), http.StatusOK, "")
	}
}

// deletePlaylist answers with the list of playlists, which htmx swaps in place of
// the page that is gone.
func deletePlaylist(st *store.Store) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := web.PathID(r)
		if err != nil {
			return err
		}
		if err := st.DeletePlaylist(r.Context(), web.UserID(r), id); err != nil {
			return err
		}
		return renderPlaylists(w, r, st, http.StatusOK, "")
	}
}

// removeTrack answers with the updated page, of which htmx swaps in the content.
func removeTrack(st *store.Store) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := web.PathID(r)
		if err != nil {
			return err
		}
		position, err := trackPosition(r.PathValue("position"))
		if err != nil {
			return err
		}
		if err := st.RemoveFromPlaylist(r.Context(), web.UserID(r), id, position); err != nil {
			return err
		}
		return renderPlaylist(w, r, st, id, shownTracks(r, 0), http.StatusOK, "")
	}
}

// moveTrack moves the track at {position} to the position in the field "to".
func moveTrack(st *store.Store) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := web.PathID(r)
		if err != nil {
			return err
		}
		from, err := trackPosition(r.PathValue("position"))
		if err != nil {
			return err
		}
		to, err := trackPosition(r.PostFormValue("to"))
		if err != nil {
			return err
		}
		if err := st.MoveInPlaylist(r.Context(), web.UserID(r), id, from, to); err != nil {
			return err
		}
		return renderPlaylist(w, r, st, id, shownTracks(r, max(from, to)), http.StatusOK, "")
	}
}

// addToPlaylist answers with a fragment that htmx puts in the song's row, so the
// page, and the music with it, stays.
func addToPlaylist(st *store.Store) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		songID, err := web.PathID(r)
		if err != nil {
			return err
		}
		playlistID, err := strconv.ParseInt(r.PostFormValue("playlist"), 10, 64)
		if err != nil {
			return fmt.Errorf("playlist %q: %w", r.PostFormValue("playlist"), apperr.ErrNotFound)
		}
		if err := st.AddToPlaylist(r.Context(), web.UserID(r), playlistID, songID); err != nil {
			return err
		}
		playlist, err := st.Playlist(r.Context(), web.UserID(r), playlistID)
		if err != nil {
			return err
		}
		views.Render(w, "added.html", playlist.Name)
		return nil
	}
}
