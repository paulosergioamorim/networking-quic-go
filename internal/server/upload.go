package server

import (
	"context"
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
		err = addUpload(r.Context(), st, form)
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

// addUpload reads the whole form before adding the file, so that the title and
// artist fields count wherever they come.
func addUpload(ctx context.Context, st *store.Store, form *multipart.Reader) error {
	var file *upload.File
	defer func() {
		if file != nil {
			file.Close()
		}
	}()
	fields := map[string]string{}
	for {
		part, err := form.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("read form: %w", err)
		}
		switch part.FormName() {
		case "file":
			// A file input left empty still sends its part, with no file name.
			if file != nil || part.FileName() == "" {
				continue
			}
			if file, err = upload.Receive(part.FileName(), part); err != nil {
				return err
			}
		case "title", "artist":
			value, err := io.ReadAll(part)
			if err != nil {
				return fmt.Errorf("read field %s: %w", part.FormName(), err)
			}
			fields[part.FormName()] = string(value)
		}
	}
	if file == nil {
		return errNoFile
	}
	return file.Add(ctx, st, fields["title"], fields["artist"])
}

func uploadError(w http.ResponseWriter, code int, msg string) {
	renderStatus(w, code, "upload_error.html", msg)
}
