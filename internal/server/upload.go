package server

import (
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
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
		if err := addUpload(r.Context(), st, file); err != nil {
			serverError(w, "upload", err)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}
}

// addUpload spools file to disk before adding it: the store needs the size up
// front to reserve the blob.
func addUpload(ctx context.Context, st *store.Store, file *multipart.Part) error {
	tmp, err := os.CreateTemp("", "upload-*.mp3")
	if err != nil {
		return fmt.Errorf("create spool file: %w", err)
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()

	size, err := io.Copy(tmp, file)
	if err != nil {
		return fmt.Errorf("spool %q: %w", file.FileName(), err)
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("rewind spool file: %w", err)
	}
	title := strings.TrimSuffix(file.FileName(), filepath.Ext(file.FileName()))
	_, _, err = st.AddSong(ctx, store.Song{Title: title, Mime: "audio/mpeg"}, tmp, size)
	return err
}
