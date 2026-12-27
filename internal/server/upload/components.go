package upload

import (
	"fmt"
	"net/http"
	"slices"

	"github.com/paulosergioamorim/networking-quic-go/internal/server/catalog"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/shared"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

// queuePage is what uploads.html shows.
type queuePage struct {
	Nav shared.Sidebar
}

// uploadResult is what upload_result.html shows.
type uploadResult struct {
	Song  store.Song  // as the catalog holds it
	Added bool        // false if it was there already
	Row   catalog.Row // of the song in the catalog; only if Added
}

// uploaded answers a successful upload, with the new row of the catalog if the
// song was added.
func uploaded(w http.ResponseWriter, r *http.Request, st *store.Store, result uploadResult) {
	if !result.Added {
		shared.Render(w, "upload_result.html", result)
		return
	}
	page, err := catalog.Load(r, st)
	if err != nil {
		shared.ServerError(w, "upload", err)
		return
	}
	i := slices.IndexFunc(page.Songs, func(s store.Song) bool { return s.ID == result.Song.ID })
	if i < 0 {
		shared.ServerError(w, "upload", fmt.Errorf("song %d: %w", result.Song.ID, store.ErrNotFound))
		return
	}
	result.Row = page.Rows()[i]
	shared.RenderStatus(w, http.StatusCreated, "upload_result.html", result)
}

func uploadError(w http.ResponseWriter, code int, msg string) {
	shared.RenderStatus(w, code, "upload_error.html", msg)
}
