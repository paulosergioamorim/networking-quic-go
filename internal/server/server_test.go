package server_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/quic-go/quic-go/http3"

	"github.com/paulosergioamorim/networking-quic-go/internal/server"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

func TestAudioOverHTTP3(t *testing.T) {
	want := []byte("ID3\x04fake mp3 bytes")
	st, id := storeWithSong(t, want)

	_, udpAddr, pool := serve(t, withSession(t, server.New(st)))

	transport := &http3.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}
	t.Cleanup(func() { transport.Close() })
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}

	resp, err := client.Get(fmt.Sprintf("https://%s/songs/%d/audio", udpAddr, id))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	got, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || resp.Proto != "HTTP/3.0" || !bytes.Equal(got, want) {
		t.Fatalf("got %d %s %q, want 200 HTTP/3.0 %q", resp.StatusCode, resp.Proto, got, want)
	}
}

func TestRegisterLoginListsCatalogOverHTTP3(t *testing.T) {
	st, _ := storeWithSong(t, []byte("ID3\x04fake mp3 bytes"))
	_, udpAddr, pool := serve(t, server.New(st))

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	transport := &http3.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}
	t.Cleanup(func() { transport.Close() })
	client := &http.Client{
		Transport: transport,
		Jar:       jar,
		Timeout:   5 * time.Second,
		// Each redirect is a step under test, so the client must not follow it.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	base := "https://" + udpAddr

	expect := func(resp *http.Response, err error, wantCode int, wantLocation, wantBody string) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != wantCode || resp.Proto != "HTTP/3.0" ||
			resp.Header.Get("Location") != wantLocation || !strings.Contains(string(body), wantBody) {
			t.Fatalf("%s %s: got %d %s Location %q body %q, want %d HTTP/3.0 Location %q containing %q",
				resp.Request.Method, resp.Request.URL.Path, resp.StatusCode, resp.Proto,
				resp.Header.Get("Location"), body, wantCode, wantLocation, wantBody)
		}
	}
	credentials := url.Values{"username": {"alice"}, "password": {"correct horse battery"}}

	resp, err := client.Get(base + "/")
	expect(resp, err, http.StatusSeeOther, "/login", "")
	resp, err = client.Get(base + "/login")
	expect(resp, err, http.StatusOK, "", `action="/register"`)
	resp, err = client.PostForm(base+"/register", credentials)
	expect(resp, err, http.StatusSeeOther, "/", "")
	resp, err = client.PostForm(base+"/login", credentials)
	expect(resp, err, http.StatusSeeOther, "/", "")
	resp, err = client.Get(base + "/")
	expect(resp, err, http.StatusOK, "", `hx-get="/player?song=`)
}

func TestTCPAdvertisesHTTP3(t *testing.T) {
	st, id := storeWithSong(t, []byte("ID3\x04fake mp3 bytes"))

	tcpAddr, udpAddr, pool := serve(t, withSession(t, server.New(st)))

	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}, ForceAttemptHTTP2: true}
	t.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}

	resp, err := client.Get(fmt.Sprintf("https://%s/songs/%d/audio", tcpAddr, id))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	_, udpPort, _ := net.SplitHostPort(udpAddr)
	wantAltSvc := fmt.Sprintf(`h3=":%s"; ma=2592000`, udpPort)
	if resp.StatusCode != http.StatusOK || resp.Proto != "HTTP/2.0" || resp.Header.Get("Alt-Svc") != wantAltSvc {
		t.Fatalf("got %d %s Alt-Svc %q, want 200 HTTP/2.0 Alt-Svc %q",
			resp.StatusCode, resp.Proto, resp.Header.Get("Alt-Svc"), wantAltSvc)
	}
}

func TestAudioRange(t *testing.T) {
	data := []byte("ID3\x04fake mp3 bytes")
	st, id := storeWithSong(t, data)

	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/songs/%d/audio", id), nil)
	req.Header.Set("Range", "bytes=4-7")
	rec := httptest.NewRecorder()
	withSession(t, server.New(st)).ServeHTTP(rec, req)

	wantRange := fmt.Sprintf("bytes 4-7/%d", len(data))
	if rec.Code != http.StatusPartialContent ||
		rec.Header().Get("Content-Range") != wantRange ||
		!bytes.Equal(rec.Body.Bytes(), data[4:8]) {
		t.Fatalf("got %d %q %q, want 206 %q %q",
			rec.Code, rec.Header().Get("Content-Range"), rec.Body.Bytes(), wantRange, data[4:8])
	}
}

func TestAudioNotFound(t *testing.T) {
	st, id := storeWithSong(t, []byte("ID3\x04fake mp3 bytes"))
	h := withSession(t, server.New(st))

	tests := []struct {
		name string
		path string
	}{
		{"unknown id", fmt.Sprintf("/songs/%d/audio", id+1)},
		{"non-numeric id", "/songs/abc/audio"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))
			if rec.Code != http.StatusNotFound {
				t.Fatalf("GET %s: got %d, want 404", tt.path, rec.Code)
			}
		})
	}
}

func TestCatalogListsSongs(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	songs := []store.Song{
		{Title: "First Song", Artist: "Some Band", Duration: 3*time.Minute + 25*time.Second + 400*time.Millisecond},
		{Title: "<b>Bold</b> & Co", Artist: "Other", Duration: 61 * time.Second},
	}
	for i, song := range songs {
		song.Mime = "audio/mpeg"
		audio := fmt.Sprintf("audio %d", i) // distinct, or the store would deduplicate them
		if _, _, err := st.AddSong(context.Background(), song, strings.NewReader(audio), int64(len(audio))); err != nil {
			t.Fatal(err)
		}
	}

	rec := httptest.NewRecorder()
	withSession(t, server.New(st)).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("GET /: got %d %q, want 200 text/html", rec.Code, rec.Header().Get("Content-Type"))
	}
	body := rec.Body.String()
	for _, want := range []string{
		"First Song", "Some Band", "3:25",
		"&lt;b&gt;Bold&lt;/b&gt; &amp; Co", "Other", "1:01",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("GET / body lacks %q", want)
		}
	}
	if strings.Contains(body, "<b>Bold</b>") {
		t.Error("GET / body has an unescaped title")
	}
}

func TestHTMXServedFromBinary(t *testing.T) {
	st, _ := storeWithSong(t, []byte("ID3\x04fake mp3 bytes"))
	h := withSession(t, server.New(st))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/static/htmx.min.js", nil))
	if rec.Code != http.StatusOK ||
		!strings.Contains(rec.Header().Get("Content-Type"), "javascript") ||
		!strings.HasPrefix(rec.Body.String(), "var htmx=") {
		t.Fatalf("GET /static/htmx.min.js: got %d %q %.20q, want 200 javascript htmx",
			rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if !strings.Contains(rec.Body.String(), `<script src="/static/htmx.min.js"></script>`) {
		t.Fatal("GET / does not load /static/htmx.min.js")
	}
}

func TestCatalogHasPlayerOutsideSwappedRegion(t *testing.T) {
	st, id := storeWithSong(t, []byte("ID3\x04fake mp3 bytes"))

	rec := httptest.NewRecorder()
	withSession(t, server.New(st)).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	body := rec.Body.String()

	if n := strings.Count(body, "<audio"); n != 1 {
		t.Fatalf("GET /: got %d <audio> elements, want 1", n)
	}
	// htmx swaps <main> when navigating; the player must sit outside it to keep playing.
	audio, mainStart, mainEnd := strings.Index(body, `<audio id="player"`), strings.Index(body, "<main"), strings.Index(body, "</main>")
	if audio < 0 || mainStart < 0 || mainEnd < 0 || (mainStart < audio && audio < mainEnd) {
		t.Fatalf("GET /: want <audio id=\"player\"> outside <main>; got audio at %d, main at %d-%d", audio, mainStart, mainEnd)
	}
	play := fmt.Sprintf(`hx-get="/player?song=%d" hx-target="#player" hx-swap="outerHTML"`, id)
	if !strings.Contains(body, play) {
		t.Fatalf("GET /: no control with %s", play)
	}
}

func TestPlayerFragment(t *testing.T) {
	st, id := storeWithSong(t, []byte("ID3\x04fake mp3 bytes"))
	h := withSession(t, server.New(st))

	tests := []struct {
		name     string
		path     string
		wantCode int
		wantBody string
	}{
		{"known song", fmt.Sprintf("/player?song=%d", id), http.StatusOK,
			fmt.Sprintf(`<audio id="player" src="/songs/%d/audio" autoplay></audio>`, id)},
		{"unknown song", fmt.Sprintf("/player?song=%d", id+1), http.StatusNotFound, ""},
		{"non-numeric id", "/player?song=abc", http.StatusNotFound, ""},
		{"nothing to play", "/player", http.StatusNotFound, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))
			if rec.Code != tt.wantCode || !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Fatalf("GET %s: got %d %q, want %d containing %q", tt.path, rec.Code, rec.Body.String(), tt.wantCode, tt.wantBody)
			}
		})
	}
}

func TestPlayerShowsNowPlaying(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	audio := "ID3\x04fake mp3 bytes"
	id, _, err := st.AddSong(context.Background(),
		store.Song{Title: "Clube da Esquina", Artist: "Milton Nascimento", Mime: "audio/mpeg"},
		strings.NewReader(audio), int64(len(audio)))
	if err != nil {
		t.Fatal(err)
	}
	h := withSession(t, server.New(st))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if !strings.Contains(rec.Body.String(), `<div id="now-playing"`) {
		t.Fatal("GET / has no #now-playing region for the player to update")
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/player?song=%d", id), nil))
	body := rec.Body.String()
	// htmx swaps an element marked hx-swap-oob into the element of the same id,
	// outside the request's target.
	for _, want := range []string{`<div id="now-playing" hx-swap-oob="true"`, "Clube da Esquina", "Milton Nascimento"} {
		if !strings.Contains(body, want) {
			t.Errorf("GET /player?song=%d body lacks %q:\n%s", id, want, body)
		}
	}
}

func TestNotFoundPage(t *testing.T) {
	st, id := storeWithSong(t, []byte("ID3\x04fake mp3 bytes"))
	h := withSession(t, server.New(st))

	for _, path := range []string{"/no-such-page", fmt.Sprintf("/player?song=%d", id+1)} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		body := rec.Body.String()
		if rec.Code != http.StatusNotFound ||
			!strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") ||
			!strings.Contains(body, `<a href="/"`) {
			t.Errorf("GET %s: got %d %q, want 404 text/html with a link to /:\n%s",
				path, rec.Code, rec.Header().Get("Content-Type"), body)
		}
	}
}

func TestServeWritesTLSKeyLog(t *testing.T) {
	st, id := storeWithSong(t, []byte("ID3\x04fake mp3 bytes"))
	var keyLog syncBuffer
	tcpAddr, udpAddr, pool := serveTLS(t, withSession(t, server.New(st)), &tls.Config{KeyLogWriter: &keyLog})

	h3 := &http3.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}
	t.Cleanup(func() { h3.Close() })
	h2 := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}, ForceAttemptHTTP2: true}
	t.Cleanup(h2.CloseIdleConnections)
	for _, req := range []struct {
		rt   http.RoundTripper
		addr string
	}{{h3, udpAddr}, {h2, tcpAddr}} {
		client := &http.Client{Transport: req.rt, Timeout: 5 * time.Second}
		resp, err := client.Get(fmt.Sprintf("https://%s/songs/%d/audio", req.addr, id))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}

	// NSS key log format: "<label> <client_random hex> <secret hex>", one
	// CLIENT_HANDSHAKE_TRAFFIC_SECRET line per TLS 1.3 connection.
	conns := map[string]bool{}
	for _, line := range strings.Split(keyLog.String(), "\n") {
		if f := strings.Fields(line); len(f) == 3 && f[0] == "CLIENT_HANDSHAKE_TRAFFIC_SECRET" {
			conns[f[1]] = true
		}
	}
	if len(conns) != 2 {
		t.Fatalf("key log holds secrets for %d connections, want 2 (QUIC and TCP):\n%s", len(conns), keyLog.String())
	}
}

func TestServeWritesQlogToQLOGDIR(t *testing.T) {
	st, id := storeWithSong(t, []byte("ID3\x04fake mp3 bytes"))
	dir := t.TempDir()
	t.Setenv("QLOGDIR", dir)
	// Registered before serve, so it runs after the server has shut down and
	// closed its connections, which finishes their qlog files.
	t.Cleanup(func() {
		deadline := time.Now().Add(2 * time.Second)
		for {
			files, _ := filepath.Glob(filepath.Join(dir, "*_server.sqlog"))
			if len(files) == 1 {
				if info, err := os.Stat(files[0]); err == nil && info.Size() > 0 {
					return
				}
			}
			if time.Now().After(deadline) {
				t.Errorf("QLOGDIR: got server qlog files %v, want one non-empty", files)
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	})
	_, udpAddr, pool := serve(t, withSession(t, server.New(st)))

	transport := &http3.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	resp, err := client.Get(fmt.Sprintf("https://%s/songs/%d/audio", udpAddr, id))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	transport.Close()
}

// syncBuffer is a bytes.Buffer safe for the server's concurrent handshakes.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// storeWithSong opens a fresh store holding a single song with the given audio.
func storeWithSong(t *testing.T, audio []byte) (*store.Store, int64) {
	t.Helper()

	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	id, _, err := st.AddSong(context.Background(),
		store.Song{Title: "t", Artist: "a", Mime: "audio/mpeg"},
		bytes.NewReader(audio), int64(len(audio)))
	if err != nil {
		t.Fatal(err)
	}
	return st, id
}

// serve runs server.Serve for h on loopback TCP and UDP ports and returns
// their addresses and a pool trusting the freshly generated certificate.
func serve(t *testing.T, h http.Handler) (tcpAddr, udpAddr string, pool *x509.CertPool) {
	t.Helper()
	return serveTLS(t, h, &tls.Config{})
}

// serveTLS is serve with a base TLS configuration, to which it adds the certificate.
func serveTLS(t *testing.T, h http.Handler, conf *tls.Config, opts ...server.ServeOption) (tcpAddr, udpAddr string, pool *x509.CertPool) {
	t.Helper()

	cert, pool := selfSignedCert(t)
	conf.Certificates = []tls.Certificate{cert}
	tcp, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	udp, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- server.Serve(ctx, tcp, udp, conf, h, opts...)
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("Serve: %v", err)
		}
	})
	return tcp.Addr().String(), udp.LocalAddr().String(), pool
}

func selfSignedCert(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "test"},
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1)},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IsCA:                  true,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}, pool
}

// withSession registers and logs in a user through h, and returns h with that
// user's session cookie added to every request.
func withSession(t *testing.T, h http.Handler) http.Handler {
	t.Helper()

	form := url.Values{"username": {"tester"}, "password": {"correct horse battery"}}.Encode()
	var cookie *http.Cookie
	for _, path := range []string{"/register", "/login"} {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("POST %s: got %d %q, want 303", path, rec.Code, rec.Body.String())
		}
		for _, c := range rec.Result().Cookies() {
			if c.Name == "session" {
				cookie = c
			}
		}
	}
	if cookie == nil {
		t.Fatal("login set no session cookie")
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.AddCookie(cookie)
		h.ServeHTTP(w, r)
	})
}

func TestPlayerAdvancesThroughTheCatalog(t *testing.T) {
	st, first := storeWithSong(t, []byte("ID3\x04first"))
	audio := "ID3\x04second"
	second, _, err := st.AddSong(context.Background(),
		store.Song{Title: "t2", Artist: "a", Mime: "audio/mpeg"}, strings.NewReader(audio), int64(len(audio)))
	if err != nil {
		t.Fatal(err)
	}
	h := withSession(t, server.New(st))
	player := func(id int64) string {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/player?song=%d", id), nil))
		return rec.Body.String()
	}

	next := fmt.Sprintf(`hx-get="/player?song=%d" hx-trigger="ended" hx-swap="outerHTML"`, second)
	if body := player(first); !strings.Contains(body, next) {
		t.Errorf("player of the first song lacks %s:\n%s", next, body)
	}
	if body := player(second); strings.Contains(body, `hx-trigger="ended"`) {
		t.Errorf("player of the last song asks for more:\n%s", body)
	}
}
