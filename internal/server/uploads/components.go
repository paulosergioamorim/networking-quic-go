package uploads

import (
	"net/http"

	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
	"github.com/paulosergioamorim/networking-quic-go/internal/web"
)

// queuePage is what uploads.html shows.
type queuePage struct {
	Nav web.Sidebar
}

// uploadResult is what upload_result.html shows.
type uploadResult struct {
	Song  songs.Song // as the catalog holds it
	Added bool       // false if it was there already
}

// uploaded answers a successful upload. A song that was added has the catalog,
// if it is showing, load itself again.
func uploaded(w http.ResponseWriter, result uploadResult) {
	code := http.StatusOK
	if result.Added {
		w.Header().Set("HX-Trigger", "catalog-changed")
		code = http.StatusCreated
	}
	views.RenderStatus(w, code, "upload_result.html", result)
}

func uploadError(w http.ResponseWriter, code int, msg string) {
	views.RenderStatus(w, code, "upload_error.html", msg)
}
