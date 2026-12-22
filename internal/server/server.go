package server

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

func New(st *store.Store) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /songs/{id}/audio", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		err = st.WithAudio(r.Context(), id, func(mime string, audio io.ReadSeeker) error {
			w.Header().Set("Content-Type", mime)
			http.ServeContent(w, r, "", time.Time{}, audio)
			return nil
		})
		if errors.Is(err, store.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			slog.Error("serve audio", "err", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
		}
	})
	return mux
}
