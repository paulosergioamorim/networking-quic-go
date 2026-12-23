package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"slices"

	"github.com/paulosergioamorim/networking-quic-go/internal/mp3"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
	"github.com/paulosergioamorim/networking-quic-go/internal/upload"
)

func addUploadRoutes(mux *http.ServeMux, st *store.Store, maxSize, quota int64) {
	mux.HandleFunc("POST /songs", uploadSong(st, maxSize, quota))
}

func uploadSong(st *store.Store, maxSize, quota int64) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxSize)
		// Streamed part by part: ParseMultipartForm would buffer the file in memory.
		form, err := r.MultipartReader()
		if err != nil {
			http.Error(w, "expected a multipart form", http.StatusBadRequest)
			return
		}
		result, err := addUpload(r.Context(), st, sessionUserID(r), quota, form)
		var tooLarge *http.MaxBytesError
		switch {
		case err == nil:
			uploaded(w, r, st, result)
		case errors.As(err, &tooLarge):
			uploadError(w, http.StatusRequestEntityTooLarge, "Arquivo grande demais.")
		case errors.Is(err, store.ErrQuotaExceeded):
			uploadError(w, http.StatusRequestEntityTooLarge, "Sua cota de armazenamento está cheia.")
		case errors.Is(err, errNoFile):
			uploadError(w, http.StatusUnprocessableEntity, "Escolha um arquivo MP3.")
		case errors.Is(err, mp3.ErrNotMP3):
			uploadError(w, http.StatusUnprocessableEntity, "O arquivo não é um MP3.")
		case errors.Is(err, upload.ErrTitleTooLong):
			uploadError(w, http.StatusUnprocessableEntity, fmt.Sprintf("Título grande demais."))
		case errors.Is(err, upload.ErrArtistTooLong):
			uploadError(w, http.StatusUnprocessableEntity, fmt.Sprintf("Nome do artista grande demais."))
		default:
			serverError(w, "upload", err)
		}
	}
}

var errNoFile = errors.New("no file in the form")

// uploadResult is what upload_result.html shows.
type uploadResult struct {
	Song  store.Song // as the catalog holds it
	Added bool       // false if it was there already
	Row   songRow    // of the song in the catalog; only if Added
}

// addUpload reads the whole form before adding the file, so that the title and
// artist fields count wherever they come.
func addUpload(ctx context.Context, st *store.Store, userID, quota int64, form *multipart.Reader) (uploadResult, error) {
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
			return uploadResult{}, fmt.Errorf("read form: %w", err)
		}
		switch part.FormName() {
		case "file":
			// A file input left empty still sends its part, with no file name.
			if file != nil || part.FileName() == "" {
				continue
			}
			if file, err = upload.Receive(part.FileName(), part); err != nil {
				return uploadResult{}, err
			}
		case "title", "artist":
			value, err := io.ReadAll(part)
			if err != nil {
				return uploadResult{}, fmt.Errorf("read field %s: %w", part.FormName(), err)
			}
			fields[part.FormName()] = string(value)
		}
	}
	if file == nil {
		return uploadResult{}, errNoFile
	}
	id, added, err := file.Add(ctx, st, userID, fields["title"], fields["artist"], store.WithinQuota(quota))
	if err != nil {
		return uploadResult{}, err
	}
	song, err := st.Song(ctx, id)
	return uploadResult{Song: song, Added: added}, err
}

// uploaded answers a successful upload, with the new row of the catalog if the
// song was added.
func uploaded(w http.ResponseWriter, r *http.Request, st *store.Store, result uploadResult) {
	if !result.Added {
		render(w, "upload_result.html", result)
		return
	}
	page, err := loadCatalog(r, st)
	if err != nil {
		serverError(w, "upload", err)
		return
	}
	i := slices.IndexFunc(page.Songs, func(s store.Song) bool { return s.ID == result.Song.ID })
	if i < 0 {
		serverError(w, "upload", fmt.Errorf("song %d: %w", result.Song.ID, store.ErrNotFound))
		return
	}
	result.Row = page.Rows()[i]
	renderStatus(w, http.StatusCreated, "upload_result.html", result)
}

func uploadError(w http.ResponseWriter, code int, msg string) {
	renderStatus(w, code, "upload_error.html", msg)
}
