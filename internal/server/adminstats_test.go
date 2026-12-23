package server_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/quic-go/quic-go/http3"

	"github.com/paulosergioamorim/networking-quic-go/internal/server"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

func TestAdminStatsListsActiveConnections(t *testing.T) {
	st := newStore(t)
	_, udpAddr, pool := serve(t, server.New(st))
	base := "https://" + udpAddr
	ana, _ := h3User(t, base, pool, "ana")
	bruno, _ := h3User(t, base, pool, "bruno")
	if err := st.SetAdmin(context.Background(), "ana", true); err != nil {
		t.Fatal(err)
	}

	code, body := get(t, ana, base+"/admin/stats")
	if code != http.StatusOK {
		t.Fatalf("GET /admin/stats as admin: got %d, want 200", code)
	}
	if !strings.Contains(body, `<caption class="visually-hidden">Conexões ativas agora</caption>`) {
		t.Error("the table of connections has no caption")
	}
	for _, user := range []string{"ana", "bruno"} {
		if !connectionRow(user).MatchString(body) {
			t.Errorf("GET /admin/stats lacks the connection of %s:\n%s", user, body)
		}
	}
	if code, _ := get(t, bruno, base+"/admin/stats"); code != http.StatusNotFound {
		t.Errorf("GET /admin/stats as a user: got %d, want 404", code)
	}
}

// connectionRow matches the table row of a connection of user: name, address,
// RTT and bytes each way.
func connectionRow(user string) *regexp.Regexp {
	return regexp.MustCompile(`<td[^>]*>` + user + `</td>\s*<td[^>]*>127\.0\.0\.1:\d+</td>\s*` +
		`<td[^>]*>\d+\.\d{2} ms</td>\s*<td[^>]*>[1-9]\d*</td>\s*<td[^>]*>[1-9]\d*</td>`)
}

// h3User registers username over an HTTP/3 connection of its own, and returns
// a client logged in on that connection and its transport.
func h3User(t *testing.T, base string, pool *x509.CertPool, username string) (*http.Client, *http3.Transport) {
	t.Helper()

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	transport := &http3.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}
	t.Cleanup(func() { transport.Close() })
	client := &http.Client{Transport: transport, Jar: jar, Timeout: 5 * time.Second}
	resp, err := client.PostForm(base+"/register",
		url.Values{"username": {username}, "password": {"correct horse battery"}})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return client, transport
}

func get(t *testing.T, client *http.Client, url string) (int, string) {
	t.Helper()

	resp, err := client.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(body)
}

func TestAdminStatsForgetsClosedConnections(t *testing.T) {
	st := newStore(t)
	_, udpAddr, pool := serve(t, server.New(st))
	base := "https://" + udpAddr
	ana, _ := h3User(t, base, pool, "ana")
	_, brunoTransport := h3User(t, base, pool, "bruno")
	if err := st.SetAdmin(context.Background(), "ana", true); err != nil {
		t.Fatal(err)
	}

	brunoTransport.Close()

	// The server learns of the close from a packet, some time after Close returns.
	deadline := time.Now().Add(2 * time.Second)
	for {
		_, body := get(t, ana, base+"/admin/stats")
		if !connectionRow("bruno").MatchString(body) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("GET /admin/stats still lists a closed connection:\n%s", body)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestSidebarLinksAdminsToAdminStats(t *testing.T) {
	st := newStore(t)
	h := withSession(t, server.New(st))
	playlist, err := st.CreatePlaylist(context.Background(), 1, "mix")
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
	if err := st.SetAdmin(context.Background(), "tester", true); err != nil {
		t.Fatal(err)
	}
	for _, path := range pages {
		if !strings.Contains(body(path), `<a href="/admin/stats">Conexões ativas</a>`) {
			t.Errorf("GET %s as admin lacks the link to /admin/stats", path)
		}
	}
	if !strings.Contains(body("/admin/stats"), `<a href="/admin/stats" aria-current="page">Conexões ativas</a>`) {
		t.Error("GET /admin/stats does not mark its link")
	}
}

func TestAdminStatsPanelRefreshesItself(t *testing.T) {
	st := newStore(t)
	h := withSession(t, server.New(st))
	if err := st.SetAdmin(context.Background(), "tester", true); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/stats", nil))

	const panel = `<div id="connections" hx-get="/admin/stats" hx-trigger="every 2s" hx-select="#connections" hx-swap="outerHTML">`
	if !strings.Contains(rec.Body.String(), panel) {
		t.Fatalf("GET /admin/stats lacks %s:\n%s", panel, rec.Body.String())
	}
}

func TestAdminStatsShowsSampleHistory(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	h := withSession(t, server.New(st))
	if err := st.SetAdmin(ctx, "tester", true); err != nil {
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
		err := st.AddConnSample(ctx, store.ConnSample{
			ConnID: "ABCDEFGHIJKLMNOP", UserID: 1, Time: at.Add(time.Duration(i) * time.Second),
			SmoothedRTT: 1500 * time.Microsecond, BytesSent: sent, BytesReceived: 333, PacketsLost: 4,
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	row := func(clock, sent string) string {
		return `<td[^>]*>09/03 ` + clock + `</td>\s*<td[^>]*>tester</td>\s*<td[^>]*>ABCDEFGH</td>\s*` +
			`<td[^>]*>1\.50 ms</td>\s*<td[^>]*>` + sent + `</td>\s*<td[^>]*>333</td>\s*<td[^>]*>4</td>`
	}
	if !strings.Contains(body(), `<caption class="visually-hidden">Histórico de amostras</caption>`) {
		t.Error("the history table has no caption")
	}
	newestFirst := regexp.MustCompile(`(?s)` + row("14:05:07", "222") + `.*` + row("14:05:06", "111"))
	if got := body(); !newestFirst.MatchString(got) {
		t.Errorf("GET /admin/stats lacks the history, newest first:\n%s", got)
	}
}
