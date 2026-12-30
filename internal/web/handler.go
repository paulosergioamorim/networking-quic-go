package web

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/paulosergioamorim/networking-quic-go/internal/apperr"
)

// HandlerFunc is a handler that leaves to its caller the answer to an error. It
// must return one only before writing to w.
type HandlerFunc func(w http.ResponseWriter, r *http.Request) error

// ServeHTTP answers apperr.ErrNotFound with the 404 page, and any other error with
// a 500 that tells only the log what happened.
func (h HandlerFunc) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	err := h(w, r)
	switch {
	case err == nil:
	case errors.Is(err, apperr.ErrNotFound):
		NotFound(w)
	default:
		slog.Error("handle request", "route", r.Pattern, "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}
