package playlists

import (
	"embed"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/paulosergioamorim/networking-quic-go/internal/apperr"
	"github.com/paulosergioamorim/networking-quic-go/internal/web"
)

const (
	unnamedPlaylist = "Dê um nome à playlist."
	pageSize        = 50
)

//go:embed templates
var templateFS embed.FS

var views = web.NewViews(templateFS)

// playlistsPage is what playlists.html shows.
type playlistsPage struct {
	Nav       web.Sidebar
	Playlists []Playlist
	Error     string
}

// playlistPage is what playlist.html shows.
type playlistPage struct {
	Nav    web.Sidebar
	ID     int64
	Name   string
	Total  int // tracks in the playlist, not only in Tracks
	Tracks []trackRow
	More   string // path of the rows that follow, if any
	Error  string
}

// trackRow is what the track-row template shows.
type trackRow struct {
	Track
	PlaylistID int64
	Total      int
}

// Routes registers the playlist pages and what changes them.
func Routes(mux *http.ServeMux, svc *Service) {
	mux.Handle("GET /playlists", listPlaylists(svc))
	mux.Handle("POST /playlists", createPlaylist(svc))
	mux.Handle("GET /playlists/{id}", showPlaylist(svc))
	mux.Handle("GET /playlists/{id}/tracks", moreTracks(svc))
	mux.Handle("PUT /playlists/{id}", renamePlaylist(svc))
	mux.Handle("DELETE /playlists/{id}", deletePlaylist(svc))
	mux.Handle("DELETE /playlists/{id}/tracks/{position}", removeTrack(svc))
	mux.Handle("POST /playlists/{id}/tracks/{position}/move", moveTrack(svc))
	mux.Handle("POST /songs/{id}/playlists", addToPlaylist(svc))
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

func listPlaylists(svc *Service) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		return renderPlaylists(w, r, svc, http.StatusOK, "")
	}
}

func createPlaylist(svc *Service) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		_, err := svc.Create(r.Context(), web.UserID(r), r.PostFormValue("name"))
		if errors.Is(err, ErrUnnamed) {
			return renderPlaylists(w, r, svc, http.StatusUnprocessableEntity, unnamedPlaylist)
		}
		if err != nil {
			return err
		}
		http.Redirect(w, r, "/playlists", http.StatusSeeOther)
		return nil
	}
}

func showPlaylist(svc *Service) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := web.PathID(r)
		if err != nil {
			return err
		}
		return renderPlaylist(w, r, svc, id, pageSize, http.StatusOK, "")
	}
}

// moreTracks answers with the rows that follow position ?after.
func moreTracks(svc *Service) web.HandlerFunc {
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
		if err := page.tracksAfter(r, svc, after, pageSize); err != nil {
			return err
		}
		views.Render(w, "track-rows", page)
		return nil
	}
}

func renamePlaylist(svc *Service) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := web.PathID(r)
		if err != nil {
			return err
		}
		err = svc.Rename(r.Context(), web.UserID(r), id, r.PostFormValue("name"))
		if errors.Is(err, ErrUnnamed) {
			// Someone else's playlist is still a 404 here.
			return renderPlaylist(w, r, svc, id, shownTracks(r, 0), http.StatusUnprocessableEntity, unnamedPlaylist)
		}
		if err != nil {
			return err
		}
		return renderPlaylist(w, r, svc, id, shownTracks(r, 0), http.StatusOK, "")
	}
}

// deletePlaylist answers with the list of playlists, which htmx swaps in place of
// the page that is gone.
func deletePlaylist(svc *Service) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := web.PathID(r)
		if err != nil {
			return err
		}
		if err := svc.Delete(r.Context(), web.UserID(r), id); err != nil {
			return err
		}
		return renderPlaylists(w, r, svc, http.StatusOK, "")
	}
}

// removeTrack answers with the updated page, of which htmx swaps in the content.
func removeTrack(svc *Service) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := web.PathID(r)
		if err != nil {
			return err
		}
		position, err := trackPosition(r.PathValue("position"))
		if err != nil {
			return err
		}
		if err := svc.RemoveTrack(r.Context(), web.UserID(r), id, position); err != nil {
			return err
		}
		return renderPlaylist(w, r, svc, id, shownTracks(r, 0), http.StatusOK, "")
	}
}

// moveTrack moves the track at {position} to the position in the field "to".
func moveTrack(svc *Service) web.HandlerFunc {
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
		if err := svc.MoveTrack(r.Context(), web.UserID(r), id, from, to); err != nil {
			return err
		}
		return renderPlaylist(w, r, svc, id, shownTracks(r, max(from, to)), http.StatusOK, "")
	}
}

// addToPlaylist answers with a fragment that htmx puts in the song's row, so the
// page, and the music with it, stays.
func addToPlaylist(svc *Service) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		songID, err := web.PathID(r)
		if err != nil {
			return err
		}
		playlistID, err := strconv.ParseInt(r.PostFormValue("playlist"), 10, 64)
		if err != nil {
			return fmt.Errorf("playlist %q: %w", r.PostFormValue("playlist"), apperr.ErrNotFound)
		}
		if err := svc.AddSong(r.Context(), web.UserID(r), playlistID, songID); err != nil {
			return err
		}
		playlist, err := svc.Get(r.Context(), web.UserID(r), playlistID)
		if err != nil {
			return err
		}
		views.Render(w, "added.html", playlist.Name)
		return nil
	}
}

// tracksAfter reads up to limit tracks after position after into page.
func (page *playlistPage) tracksAfter(r *http.Request, svc *Service, after, limit int) error {
	listing, err := svc.Tracks(r.Context(), web.UserID(r), page.ID, after, limit)
	if err != nil {
		return err
	}
	page.Total = listing.Total
	for _, t := range listing.Tracks {
		page.Tracks = append(page.Tracks, trackRow{Track: t, PlaylistID: page.ID, Total: listing.Total})
	}
	if listing.More {
		page.More = fmt.Sprintf("/playlists/%d/tracks?after=%d", page.ID, listing.Tracks[len(listing.Tracks)-1].Position)
	}
	return nil
}

// shownTracks is how many tracks to answer with after a change: those the page
// says it has loaded, and enough to include position, in whole pages.
func shownTracks(r *http.Request, position int) int {
	// A missing or malformed count is that of the first page.
	shown, _ := strconv.Atoi(r.FormValue("shown"))
	shown = max(shown, position+1, 1)
	return (shown + pageSize - 1) / pageSize * pageSize
}

// renderPlaylist answers with the whole page, holding the first limit tracks.
func renderPlaylist(w http.ResponseWriter, r *http.Request, svc *Service, id int64, limit, code int, formError string) error {
	playlist, err := svc.Get(r.Context(), web.UserID(r), id)
	if err != nil {
		return err
	}
	page := playlistPage{Nav: web.SidebarFor(r, "playlists"), ID: id, Name: playlist.Name, Error: formError}
	if err := page.tracksAfter(r, svc, -1, limit); err != nil {
		return err
	}
	views.RenderStatus(w, code, "playlist.html", page)
	return nil
}

func renderPlaylists(w http.ResponseWriter, r *http.Request, svc *Service, code int, formError string) error {
	playlists, err := svc.List(r.Context(), web.UserID(r))
	if err != nil {
		return err
	}
	views.RenderStatus(w, code, "playlists.html", playlistsPage{Nav: web.SidebarFor(r, "playlists"), Playlists: playlists, Error: formError})
	return nil
}
