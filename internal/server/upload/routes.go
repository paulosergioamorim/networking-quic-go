package upload

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"mime/multipart"
	"net/http"

	"github.com/paulosergioamorim/networking-quic-go/internal/mp3"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/shared"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
	"github.com/paulosergioamorim/networking-quic-go/internal/upload"
)

// Routes registers the upload of songs.
func Routes(mux *http.ServeMux, st *store.Store, maxSize, quota int64) {
	mux.HandleFunc("POST /songs", uploadSong(st, maxSize, quota))
	mux.HandleFunc("GET /uploads", uploadQueue(st))
}

func uploadQueue(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		nav, err := shared.SidebarFor(r, st, "uploads")
		if err != nil {
			shared.ServerError(w, "uploads", err)
			return
		}
		shared.Render(w, "uploads.html", queuePage{Nav: nav})
	}
}

func uploadSong(st *store.Store, maxSize, quota int64) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxSize)
		form, err := r.MultipartReader()
		if err != nil {
			http.Error(w, "expected a multipart form", http.StatusBadRequest)
			return
		}
		result, err := addUpload(r.Context(), st, shared.UserID(r), quota, form)
		var tooLarge *http.MaxBytesError
		switch {
		case err == nil:
			uploaded(w, r, st, result)
		case errors.As(err, &tooLarge):
			uploadError(w, http.StatusRequestEntityTooLarge, "Arquivo grande demais.")
		case errors.Is(err, multipart.ErrMessageTooLarge):
			uploadError(w, http.StatusRequestEntityTooLarge, "Formulário grande demais.")
		case errors.Is(err, store.ErrQuotaExceeded):
			uploadError(w, http.StatusRequestEntityTooLarge, "Sua cota de armazenamento está cheia.")
		case errors.Is(err, errNoFile):
			uploadError(w, http.StatusUnprocessableEntity, "Escolha um arquivo MP3.")
		case errors.Is(err, mp3.ErrNotMP3):
			uploadError(w, http.StatusUnprocessableEntity, "O arquivo não é um MP3.")
		case errors.Is(err, upload.ErrTitleTooLong):
			uploadError(w, http.StatusUnprocessableEntity, "Título grande demais.")
		case errors.Is(err, upload.ErrArtistTooLong):
			uploadError(w, http.StatusUnprocessableEntity, "Nome do artista grande demais.")
		default:
			shared.ServerError(w, "upload", err)
		}
	}
}

var errNoFile = errors.New("no file in the form")

// addUpload reads the whole form before adding the file, so that the title and
// artist fields count wherever they come.
func addUpload(ctx context.Context, st *store.Store, userID, quota int64, reader *multipart.Reader) (uploadResult, error) {
	// With no memory for files, ReadForm writes each one to a temporary file.
	form, err := reader.ReadForm(0)
	if err != nil {
		return uploadResult{}, fmt.Errorf("read form: %w", err)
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
		return uploadResult{}, errNoFile
	}
	file, err := files[0].Open()
	if err != nil {
		return uploadResult{}, fmt.Errorf("open %q: %w", files[0].Filename, err)
	}
	defer func() { _ = file.Close() }()

	value := func(name string) string {
		if values := form.Value[name]; len(values) > 0 {
			return values[0]
		}
		return ""
	}
	id, added, err := upload.Add(ctx, st, file, files[0].Size, files[0].Filename, userID,
		value("title"), value("artist"), store.WithinQuota(quota))
	if err != nil {
		return uploadResult{}, err
	}
	song, err := st.Song(ctx, id)
	return uploadResult{Song: song, Added: added}, err
}
