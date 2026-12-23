package server

import (
	"errors"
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
		file, err := form.NextPart()
		if err != nil {
			http.Error(w, "missing file", http.StatusBadRequest)
			return
		}
		err = upload.Add(r.Context(), st, file.FileName(), file)
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "file too large", http.StatusRequestEntityTooLarge)
			return
		}
		if errors.Is(err, mp3.ErrNotMP3) {
			http.Error(w, "not an MP3 file", http.StatusUnprocessableEntity)
			return
		}
		if err != nil {
			serverError(w, "upload", err)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}
}
