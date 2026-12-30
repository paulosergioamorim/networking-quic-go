package uploads

import (
	"embed"
	"errors"
	"fmt"
	"log/slog"
	"mime/multipart"
	"net/http"

	"github.com/paulosergioamorim/networking-quic-go/internal/mp3"
	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
	"github.com/paulosergioamorim/networking-quic-go/internal/web"
)

//go:embed templates
var templateFS embed.FS

var views = web.NewViews(templateFS)

// queuePage is what uploads.html shows.
type queuePage struct {
	Nav web.Sidebar
}

// Routes registers the upload of songs, in requests of up to maxSize bytes.
func Routes(mux *http.ServeMux, svc *Service, maxSize int64) {
	mux.Handle("POST /songs", uploadSong(svc, maxSize))
	mux.HandleFunc("GET /uploads", showQueue)
}

func showQueue(w http.ResponseWriter, r *http.Request) {
	views.Render(w, "uploads.html", queuePage{Nav: web.SidebarFor(r, "uploads")})
}

func uploadSong(svc *Service, maxSize int64) web.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		r.Body = http.MaxBytesReader(w, r.Body, maxSize)
		form, err := r.MultipartReader()
		if err != nil {
			http.Error(w, "expected a multipart form", http.StatusBadRequest)
			return nil
		}
		result, err := uploadForm(r, svc, form)
		var tooLarge *http.MaxBytesError
		switch {
		case err == nil:
			uploaded(w, result)
		case errors.As(err, &tooLarge):
			uploadError(w, http.StatusRequestEntityTooLarge, "Arquivo grande demais.")
		case errors.Is(err, multipart.ErrMessageTooLarge):
			uploadError(w, http.StatusRequestEntityTooLarge, "Formulário grande demais.")
		case errors.Is(err, songs.ErrQuotaExceeded):
			uploadError(w, http.StatusRequestEntityTooLarge, "Sua cota de armazenamento está cheia.")
		case errors.Is(err, errNoFile):
			uploadError(w, http.StatusUnprocessableEntity, "Escolha um arquivo MP3.")
		case errors.Is(err, mp3.ErrNotMP3):
			uploadError(w, http.StatusUnprocessableEntity, "O arquivo não é um MP3.")
		case errors.Is(err, ErrTitleTooLong):
			uploadError(w, http.StatusUnprocessableEntity, "Título grande demais.")
		case errors.Is(err, ErrArtistTooLong):
			uploadError(w, http.StatusUnprocessableEntity, "Nome do artista grande demais.")
		default:
			return err
		}
		return nil
	}
}

var errNoFile = errors.New("no file in the form")

// uploadForm reads the whole form before uploading the file, so that the title and
// artist fields count wherever they come.
func uploadForm(r *http.Request, svc *Service, reader *multipart.Reader) (Result, error) {
	// With no memory for files, ReadForm writes each one to a temporary file.
	form, err := reader.ReadForm(0)
	if err != nil {
		return Result{}, fmt.Errorf("read form: %w", err)
	}
	defer func() {
		if err := form.RemoveAll(); err != nil {
			slog.Error("upload: remove temporary files", "err", err)
		}
	}()

	// A file input left empty sends a part with no file name, which ReadForm
	// takes as a text field.
	files := form.File["file"]
	if len(files) == 0 {
		return Result{}, errNoFile
	}
	content, err := files[0].Open()
	if err != nil {
		return Result{}, fmt.Errorf("open %q: %w", files[0].Filename, err)
	}
	defer func() { _ = content.Close() }()

	value := func(name string) string {
		if values := form.Value[name]; len(values) > 0 {
			return values[0]
		}
		return ""
	}
	return svc.Upload(r.Context(), web.UserID(r), File{
		Content: content,
		Size:    files[0].Size,
		Name:    files[0].Filename,
		Title:   value("title"),
		Artist:  value("artist"),
	})
}

// uploaded answers a successful upload. A song that was added has the catalog,
// if it is showing, load itself again.
func uploaded(w http.ResponseWriter, result Result) {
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
