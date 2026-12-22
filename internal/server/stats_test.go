package server_test

import (
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/quic-go/quic-go/http3"

	"github.com/paulosergioamorim/networking-quic-go/internal/server"
)

const fallbackWarning = "Conexão por TCP"

func TestStatsWarnsOfTCPFallback(t *testing.T) {
	h := withSession(t, server.New(newStore(t)))

	for _, proto := range []string{"HTTP/1.1", "HTTP/2.0"} {
		req := httptest.NewRequest(http.MethodGet, "/stats", nil)
		req.Proto = proto
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), fallbackWarning) {
			t.Errorf("GET /stats over %s: got %d, want 200 containing %q:\n%s",
				proto, rec.Code, fallbackWarning, rec.Body.String())
		}
	}
}

func TestStatsShowsRTTOverHTTP3(t *testing.T) {
	_, udpAddr, pool := serve(t, withSession(t, server.New(newStore(t))))

	transport := &http3.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}
	t.Cleanup(func() { transport.Close() })
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}

	resp, err := client.Get("https://" + udpAddr + "/stats")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}

	for _, m := range []struct{ label, value string }{
		{"RTT mínimo", `\d+\.\d{2} ms`},
		{"Último RTT", `\d+\.\d{2} ms`},
		{"Desvio do RTT", `\d+\.\d{2} ms`},
		// The handshake alone has moved bytes both ways.
		{"Bytes enviados", `[1-9]\d*`},
		{"Bytes recebidos", `[1-9]\d*`},
		{"Bytes perdidos", `\d+`},
		{"Pacotes enviados", `[1-9]\d*`},
		{"Pacotes recebidos", `[1-9]\d*`},
		{"Pacotes perdidos", `\d+`},
	} {
		if !regexp.MustCompile(`<dt>` + m.label + `</dt>\s*<dd>` + m.value + `</dd>`).Match(body) {
			t.Errorf("GET /stats lacks %q with a value like %s", m.label, m.value)
		}
	}
	// A zero RTT would mean the page did not read it from the connection.
	rtt := regexp.MustCompile(`<dt>RTT</dt>\s*<dd>(\d+\.\d{2}) ms</dd>`).FindSubmatch(body)
	if resp.StatusCode != http.StatusOK || rtt == nil || string(rtt[1]) == "0.00" {
		t.Fatalf("GET /stats: got %d, want 200 with a non-zero RTT:\n%s", resp.StatusCode, body)
	}
	if strings.Contains(string(body), fallbackWarning) {
		t.Errorf("GET /stats over HTTP/3 warns of a TCP fallback:\n%s", body)
	}
}

func TestSidebarLinksToStats(t *testing.T) {
	h := withSession(t, server.New(newStore(t)))

	for path, link := range map[string]string{
		"/":          `<a href="/stats">Conexão</a>`,
		"/playlists": `<a href="/stats">Conexão</a>`,
		"/stats":     `<a href="/stats" aria-current="page">Conexão</a>`,
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if !strings.Contains(rec.Body.String(), link) {
			t.Errorf("GET %s lacks %s", path, link)
		}
	}
}

// The panel replaces itself, so that over TCP it also notices the move to HTTP/3.
func TestStatsPanelRefreshesItself(t *testing.T) {
	h := withSession(t, server.New(newStore(t)))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/stats", nil))

	const panel = `<div id="stats" hx-get="/stats" hx-trigger="every 2s" hx-select="#stats" hx-swap="outerHTML">`
	if !strings.Contains(rec.Body.String(), panel) {
		t.Fatalf("GET /stats lacks %s:\n%s", panel, rec.Body.String())
	}
}
