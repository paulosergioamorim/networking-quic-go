package server

import (
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"

	"github.com/paulosergioamorim/networking-quic-go/internal/mp3"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
	"github.com/paulosergioamorim/networking-quic-go/internal/upload"
)

func addUploadRoutes(mux *http.ServeMux, st *store.Store, maxSize int64) {
	mux.HandleFunc("POST /songs", uploadSong(st, maxSize))
}

func uploadSong(st *store.Store, maxSize int64) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxSize)
		// Streamed part by part: ParseMultipartForm would buffer the file in memory.
		form, err := r.MultipartReader()
		if err != nil {
			http.Error(w, "expected a multipart form", http.StatusBadRequest)
			return
		}
		file, err := filePart(form)
		if err == nil {
			err = upload.Add(r.Context(), st, file.FileName(), file)
		}
		var tooLarge *http.MaxBytesError
		switch {
		case err == nil:
			w.WriteHeader(http.StatusCreated)
		case errors.As(err, &tooLarge):
			uploadError(w, http.StatusRequestEntityTooLarge, "Arquivo grande demais.")
		case errors.Is(err, errNoFile):
			uploadError(w, http.StatusUnprocessableEntity, "Escolha um arquivo MP3.")
		case errors.Is(err, mp3.ErrNotMP3):
			uploadError(w, http.StatusUnprocessableEntity, "O arquivo não é um MP3.")
		default:
			serverError(w, "upload", err)
		}
	}
}

var errNoFile = errors.New("no file in the form")

// filePart advances form to the chosen file. A file input left empty still
// sends its part, with no file name.
func filePart(form *multipart.Reader) (*multipart.Part, error) {
	for {
		part, err := form.NextPart()
		if err == io.EOF {
			return nil, errNoFile
		}
		if err != nil {
			return nil, fmt.Errorf("read form: %w", err)
		}
		if part.FormName() == "file" && part.FileName() != "" {
			return part, nil
		}
	}
}

func uploadError(w http.ResponseWriter, code int, msg string) {
	renderStatus(w, code, "upload_error.html", msg)
}
