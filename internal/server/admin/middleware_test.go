package admin_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/server"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/servertest"
)

func TestAdminRoutesHiddenFromOthers(t *testing.T) {
	st := servertest.NewStore(t)
	h := server.New(st)
	cookie := servertest.Register(h, "ana", "correct horse battery").Result().Cookies()[0]
	get := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	unknown := get("/no-such-page")

	// Indistinguishable from a page that does not exist, "/admin" included:
	// a redirect to "/admin/" would give it away.
	for _, path := range []string{"/admin", "/admin/", "/admin/no-such-page"} {
		if rec := get(path); rec.Code != http.StatusNotFound || rec.Body.String() != unknown.Body.String() {
			t.Errorf("GET %s as a user: got %d, want the 404 page", path, rec.Code)
		}
	}

	if err := servertest.Accounts(st).SetAdmin(context.Background(), "ana", true); err != nil {
		t.Fatal(err)
	}
	// The same session: the role is read on each request.
	if rec := get("/admin/stats"); rec.Code != http.StatusOK {
		t.Errorf("GET /admin/stats as an admin: got %d, want 200", rec.Code)
	}
	if rec := get("/admin/no-such-page"); rec.Code != http.StatusNotFound {
		t.Errorf("GET /admin/no-such-page as an admin: got %d, want 404", rec.Code)
	}

	if err := servertest.Accounts(st).SetAdmin(context.Background(), "ana", false); err != nil {
		t.Fatal(err)
	}
	if rec := get("/admin/stats"); rec.Code != http.StatusNotFound {
		t.Errorf("GET /admin/stats after losing the role: got %d, want 404", rec.Code)
	}
}
