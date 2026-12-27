package uploads

import (
	"net/http"

	"github.com/paulosergioamorim/networking-quic-go/internal/server/shared"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

// queuePage is what uploads.html shows.
type queuePage struct {
	Nav shared.Sidebar
}

// uploadResult is what upload_result.html shows.
type uploadResult struct {
	Song  store.Song // as the catalog holds it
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
	shared.RenderStatus(w, code, "upload_result.html", result)
}

func uploadError(w http.ResponseWriter, code int, msg string) {
	shared.RenderStatus(w, code, "upload_error.html", msg)
}
