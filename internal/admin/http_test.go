package admin_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/connections"
	"github.com/paulosergioamorim/networking-quic-go/internal/server"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/servertest"
	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
)

func TestAdminUpdatesSong(t *testing.T) {
	st := servertest.NewStore(t)
	h := server.New(st)
	admin := servertest.Register(h, "ana", "correct horse battery").Result().Cookies()[0]
	user := servertest.Register(h, "bia", "correct horse battery").Result().Cookies()[0]
	ctx := context.Background()
	if err := servertest.Accounts(st).SetAdmin(ctx, "ana", true); err != nil {
		t.Fatal(err)
	}
	id, _, err := servertest.Songs(st).Add(ctx, songs.Song{Title: "faixa01", Artist: "desconhecido", Mime: "audio/mpeg"}, strings.NewReader("a"), 1)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/admin/songs/%d", id)

	// Each step starts from what the previous ones left.
	steps := []struct {
		name       string
		cookie     *http.Cookie
		path       string
		form       url.Values
		wantCode   int
		wantTitle  string
		wantArtist string
	}{
		{"not an admin", user, path, url.Values{"title": {"x"}}, http.StatusNotFound, "faixa01", "desconhecido"},
		{"both fields", admin, path, url.Values{"title": {" Aquarela "}, "artist": {"Toquinho"}}, http.StatusNoContent, "Aquarela", "Toquinho"},
		{"title only", admin, path, url.Values{"title": {"O Caderno"}}, http.StatusNoContent, "O Caderno", "Toquinho"},
		{"artist only", admin, path, url.Values{"artist": {"Chico"}}, http.StatusNoContent, "O Caderno", "Chico"},
		{"artist cleared", admin, path, url.Values{"artist": {""}}, http.StatusNoContent, "O Caderno", ""},
		{"blank title", admin, path, url.Values{"title": {"  "}, "artist": {"x"}}, http.StatusUnprocessableEntity, "O Caderno", ""},
		{"unknown song", admin, fmt.Sprintf("/admin/songs/%d", id+1), url.Values{"title": {"x"}}, http.StatusNotFound, "O Caderno", ""},
		{"id not a number", admin, "/admin/songs/abc", url.Values{"title": {"x"}}, http.StatusNotFound, "O Caderno", ""},
	}
	for _, step := range steps {
		req := httptest.NewRequest(http.MethodPatch, step.path, strings.NewReader(step.form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(step.cookie)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != step.wantCode {
			t.Errorf("%s: got %d, want %d", step.name, rec.Code, step.wantCode)
		}
		song, err := servertest.Songs(st).Get(ctx, id)
		if err != nil || song.Title != step.wantTitle || song.Artist != step.wantArtist {
			t.Errorf("%s: stored %q by %q, err %v; want %q by %q", step.name, song.Title, song.Artist, err, step.wantTitle, step.wantArtist)
		}
	}
}

func TestCatalogEditingOfferedToAdminsOnly(t *testing.T) {
	st := servertest.NewStore(t)
	h := server.New(st)
	user := servertest.Register(h, "bia", "correct horse battery").Result().Cookies()[0]
	ctx := context.Background()
	id, _, err := servertest.Songs(st).Add(ctx, songs.Song{Title: "faixa01", Mime: "audio/mpeg"}, strings.NewReader("a"), 1)
	if err != nil {
		t.Fatal(err)
	}
	catalog := func(cookie *http.Cookie) string {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Body.String()
	}
	if page := catalog(user); strings.Contains(page, fmt.Sprintf("/admin/songs/%d", id)) {
		t.Errorf("user's catalog offers editing: %q", page)
	}
}

func TestAdminStatsListsActiveConnections(t *testing.T) {
	st := servertest.NewStore(t)
	_, udpAddr, pool := servertest.Serve(t, server.New(st))
	base := "https://" + udpAddr
	ana, _ := servertest.H3User(t, base, pool, "ana")
	bruno, _ := servertest.H3User(t, base, pool, "bruno")
	if err := servertest.Accounts(st).SetAdmin(context.Background(), "ana", true); err != nil {
		t.Fatal(err)
	}

	code, body := servertest.Get(t, ana, base+"/admin/stats")
	if code != http.StatusOK {
		t.Fatalf("GET /admin/stats as admin: got %d, want 200", code)
	}
	if !strings.Contains(body, `>Conexões ativas agora</caption>`) {
		t.Error("the table of connections has no caption")
	}
	for _, user := range []string{"ana", "bruno"} {
		if !connectionRow(user).MatchString(servertest.VisibleText(body)) {
			t.Errorf("GET /admin/stats lacks the connection of %s:\n%s", user, body)
		}
	}
	if code, _ := servertest.Get(t, bruno, base+"/admin/stats"); code != http.StatusNotFound {
		t.Errorf("GET /admin/stats as a user: got %d, want 404", code)
	}
}

// connectionRow matches the table row of a connection of user: name, address,
// RTT and bytes each way.
func connectionRow(user string) *regexp.Regexp {
	return regexp.MustCompile(user + ` 127\.0\.0\.1:\d+ \d+\.\d{2} ms [1-9]\d* [1-9]\d*`)
}

func TestAdminStatsForgetsClosedConnections(t *testing.T) {
	st := servertest.NewStore(t)
	_, udpAddr, pool := servertest.Serve(t, server.New(st))
	base := "https://" + udpAddr
	ana, _ := servertest.H3User(t, base, pool, "ana")
	_, brunoTransport := servertest.H3User(t, base, pool, "bruno")
	if err := servertest.Accounts(st).SetAdmin(context.Background(), "ana", true); err != nil {
		t.Fatal(err)
	}

	brunoTransport.Close()

	// The server learns of the close from a packet, some time after Close returns.
	deadline := time.Now().Add(2 * time.Second)
	for {
		_, body := servertest.Get(t, ana, base+"/admin/stats")
		if !connectionRow("bruno").MatchString(servertest.VisibleText(body)) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("GET /admin/stats still lists a closed connection:\n%s", body)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestSidebarLinksAdminsToAdminStats(t *testing.T) {
	st := servertest.NewStore(t)
	h := servertest.WithSession(t, server.New(st))
	playlist, err := servertest.Playlists(st).Create(context.Background(), 1, "mix")
	if err != nil {
		t.Fatal(err)
	}
	pages := []string{"/", "/playlists", fmt.Sprintf("/playlists/%d", playlist), "/stats"}
	body := func(path string) string {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec.Body.String()
	}

	for _, path := range pages {
		if strings.Contains(body(path), `href="/admin/stats"`) {
			t.Errorf("GET %s as a user links to /admin/stats", path)
		}
	}
	if err := servertest.Accounts(st).SetAdmin(context.Background(), "tester", true); err != nil {
		t.Fatal(err)
	}
	for _, path := range pages {
		if !strings.Contains(body(path), `href="/admin/stats"`) {
			t.Errorf("GET %s as admin lacks the link to /admin/stats", path)
		}
	}
}

func TestAdminStatsShowsSampleHistory(t *testing.T) {
	st := servertest.NewStore(t)
	ctx := context.Background()
	h := servertest.WithSession(t, server.New(st))
	if err := servertest.Accounts(st).SetAdmin(ctx, "tester", true); err != nil {
		t.Fatal(err)
	}
	body := func() string {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/stats", nil))
		return rec.Body.String()
	}
	if !strings.Contains(body(), "Nenhuma amostra gravada") {
		t.Error("GET /admin/stats with no samples does not say so")
	}

	// Local time, which is what the page shows.
	at := time.Date(2026, 3, 9, 14, 5, 6, 0, time.Local)
	for i, sent := range []uint64{111, 222} {
		err := connections.NewService(st.DB()).AddSample(ctx, connections.Sample{
			ConnID: "ABCDEFGHIJKLMNOP", UserID: 1, Time: at.Add(time.Duration(i) * time.Second),
			SmoothedRTT: 1500 * time.Microsecond, BytesSent: sent, BytesReceived: 333, PacketsLost: 4,
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	row := func(clock, sent string) string {
		return `09/03 ` + clock + ` tester ABCDEFGH 1\.50 ms ` + sent + ` 333 4`
	}
	newestFirst := regexp.MustCompile(row("14:05:07", "222") + `.*` + row("14:05:06", "111"))
	if got := body(); !newestFirst.MatchString(servertest.VisibleText(got)) {
		t.Errorf("GET /admin/stats lacks the history, newest first:\n%s", got)
	}
}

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
