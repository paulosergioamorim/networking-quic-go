package shared

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

//go:embed templates
var templateFS embed.FS

// base holds what pages have in common. It is cloned by NewViews, which only
// works before its first execution, hence at package initialization.
var base = template.Must(template.New("").Funcs(template.FuncMap{
	"dec":      func(i int) int { return i - 1 },
	"duration": formatDuration,
	"inc":      func(i int) int { return i + 1 },
	"millis":   formatMillis,
}).ParseFS(templateFS, "templates/*.html"))

// Views are the templates of one package, along with the shared ones.
type Views struct{ templates *template.Template }

// NewViews parses the templates directory of files over the shared templates. It
// panics on a malformed one, so call it to initialize a package variable.
func NewViews(files fs.FS) Views {
	return Views{template.Must(template.Must(base.Clone()).ParseFS(files, "templates/*.html"))}
}

var common = Views{template.Must(base.Clone())}

// Sidebar is what the sidebar of a page shows: the section it is in, and whether
// to link to the admin pages.
type Sidebar struct {
	Current string
	Admin   bool
}

func SidebarFor(r *http.Request, st *store.Store, current string) (Sidebar, error) {
	admin, err := st.IsAdmin(r.Context(), UserID(r))
	return Sidebar{Current: current, Admin: admin}, err
}

// Render executes the named template into a buffer first, so a failing
// template yields a clean 500 instead of a half-written page.
func (v Views) Render(w http.ResponseWriter, name string, data any) {
	v.RenderStatus(w, http.StatusOK, name, data)
}

func (v Views) RenderStatus(w http.ResponseWriter, code int, name string, data any) {
	var buf bytes.Buffer
	if err := v.templates.ExecuteTemplate(&buf, name, data); err != nil {
		ServerError(w, "render "+name, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	if _, err := buf.WriteTo(w); err != nil {
		slog.Debug("write response", "template", name, "err", err)
	}
}

func NotFound(w http.ResponseWriter) {
	common.RenderStatus(w, http.StatusNotFound, "notfound.html", nil)
}

func ServerError(w http.ResponseWriter, msg string, err error) {
	slog.Error(msg, "err", err)
	http.Error(w, "internal error", http.StatusInternalServerError)
}

// formatDuration renders d as m:ss, truncating partial seconds.
func formatDuration(d time.Duration) string {
	secs := int(d / time.Second)
	return fmt.Sprintf("%d:%02d", secs/60, secs%60)
}

// formatMillis renders d in milliseconds, to the hundredth: round trips on a
// local network take less than one.
func formatMillis(d time.Duration) string {
	return fmt.Sprintf("%.2f ms", float64(d)/float64(time.Millisecond))
}
