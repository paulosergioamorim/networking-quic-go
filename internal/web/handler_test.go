package web_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/apperr"
	"github.com/paulosergioamorim/networking-quic-go/internal/web"
)

func TestHandlerFuncAnswersErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		code int
		body string
	}{
		{"none", nil, http.StatusOK, "done"},
		{"not found", fmt.Errorf("song 7: %w", apperr.ErrNotFound), http.StatusNotFound, "Página não encontrada."},
		{"other", errors.New("disk full"), http.StatusInternalServerError, "internal error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := web.HandlerFunc(func(w http.ResponseWriter, r *http.Request) error {
				if tc.err == nil {
					fmt.Fprint(w, "done")
				}
				return tc.err
			})
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
			body := rec.Body.String()
			if rec.Code != tc.code || !strings.Contains(body, tc.body) {
				t.Errorf("got %d %q, want %d with %q", rec.Code, body, tc.code, tc.body)
			}
			if tc.err != nil && strings.Contains(body, tc.err.Error()) {
				t.Errorf("the answer reveals the error: %q", body)
			}
		})
	}
}
