package server

import (
	"errors"
	"net/http"

	"github.com/paulosergioamorim/networking-quic-go/internal/mp3"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
	"github.com/paulosergioamorim/networking-quic-go/internal/upload"
)

func addUploadRoutes(mux *http.ServeMux, st *store.Store) {
	mux.HandleFunc("POST /songs", uploadSong(st))
}

func uploadSong(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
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
