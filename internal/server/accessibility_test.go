package server_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/server"
)

// A live region is only announced if it is on the page before its text arrives.
func TestUploadResultIsALiveRegion(t *testing.T) {
	st := newStore(t)
	h := server.New(st)
	cookies := register(h, "ana", "correct horse battery").Result().Cookies()

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), `<div id="upload-result" role="status">`) {
		t.Error("the catalog has no live region waiting for the upload result")
	}
}
