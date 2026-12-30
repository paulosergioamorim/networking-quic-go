// Package servertest holds what the tests of the server packages share.
package servertest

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
	"html"
	"io"
	"math/big"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/quic-go/quic-go/http3"

	"github.com/paulosergioamorim/networking-quic-go/internal/accounts"
	"github.com/paulosergioamorim/networking-quic-go/internal/auth"
	"github.com/paulosergioamorim/networking-quic-go/internal/playlists"
	"github.com/paulosergioamorim/networking-quic-go/internal/server"
	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

// H3User registers username over an HTTP/3 connection of its own, and returns
// a client logged in on that connection and its transport.
func H3User(t testing.TB, base string, pool *x509.CertPool, username string) (*http.Client, *http3.Transport) {
	t.Helper()

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	transport := &http3.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}
	t.Cleanup(func() { _ = transport.Close() })
	client := &http.Client{Transport: transport, Jar: jar, Timeout: 5 * time.Second}
	resp, err := client.PostForm(base+"/register",
		url.Values{"username": {username}, "password": {"correct horse battery"}})
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return client, transport
}

func Get(t testing.TB, client *http.Client, url string) (int, string) {
	t.Helper()

	resp, err := client.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(body)
}

// AddNumberedSongs adds n songs titled "Song 01", "Song 02"… in reverse, whose
// artists sort the opposite way, and returns their ids by number.
func AddNumberedSongs(t testing.TB, st *store.Store, n int) []int64 {
	t.Helper()
	ids := make([]int64, n+1)
	for i := n; i > 0; i-- {
		id, _, err := Songs(st).Add(context.Background(),
			songs.Song{Title: fmt.Sprintf("Song %02d", i), Artist: fmt.Sprintf("Artist %02d", n-i), Mime: "audio/mpeg"},
			strings.NewReader(fmt.Sprintf("%02d", i)), 2)
		if err != nil {
			t.Fatal(err)
		}
		ids[i] = id
	}
	return ids
}

var (
	ListedTitle = regexp.MustCompile(`aria-label="Tocar (Song \d+)"`)
	nextPage    = regexp.MustCompile(`hx-get="(/(?:songs|playlists/\d+/tracks)\?[^"]*(?:id|after)=[^"]*)"`)
)

func Send(t testing.TB, h http.Handler, method, path string, form url.Values) string {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s %s: got %d %q, want 200", method, path, rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

// Walk follows the "load more" links from path and returns the titles of each page.
func Walk(t testing.TB, h http.Handler, path string) (pages [][]string) {
	t.Helper()
	for path != "" && len(pages) < 5 {
		body := Send(t, h, http.MethodGet, path, nil)
		var titles []string
		for _, m := range ListedTitle.FindAllStringSubmatch(body, -1) {
			titles = append(titles, m[1])
		}
		pages = append(pages, titles)
		path = ""
		if m := nextPage.FindStringSubmatch(body); m != nil {
			path = html.UnescapeString(m[1])
		}
	}
	return pages
}

func SongTitles(from, to int) []string {
	var want []string
	step := 1
	if to < from {
		step = -1
	}
	for i := from; i != to+step; i += step {
		want = append(want, fmt.Sprintf("Song %02d", i))
	}
	return want
}

// NewCheapSite hashes at a trivial cost: these tests make many attempts.
func NewCheapSite(t testing.TB) http.Handler {
	t.Helper()
	cheap := auth.Params{MemoryKiB: 64, Time: 1, Threads: 1}
	return server.New(NewStore(t), server.WithHashParams(cheap))
}

func NewSite(t testing.TB) http.Handler {
	t.Helper()
	return server.New(NewStore(t))
}

func NewStore(t testing.TB) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

// Accounts is the accounts service over the database of st.
func Accounts(st *store.Store) *accounts.Service {
	return accounts.NewService(st.DB(), auth.DefaultParams)
}

// Songs is the catalog in the database of st.
func Songs(st *store.Store) *songs.Service {
	return songs.NewService(st.DB(), playlists.ForgetSong)
}

// Playlists is the playlists service over the database of st.
func Playlists(st *store.Store) *playlists.Service {
	return playlists.NewService(st.DB())
}

func Register(h http.Handler, username, password string) *httptest.ResponseRecorder {
	form := url.Values{"username": {username}, "password": {password}}.Encode()
	req := httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// StoreWithSong opens a fresh store holding a single song with the given audio.
func StoreWithSong(t testing.TB, audio []byte) (*store.Store, int64) {
	t.Helper()

	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	id, _, err := Songs(st).Add(context.Background(),
		songs.Song{Title: "t", Artist: "a", Mime: "audio/mpeg"},
		bytes.NewReader(audio), int64(len(audio)))
	if err != nil {
		t.Fatal(err)
	}
	return st, id
}

// Serve runs server.Serve for h on loopback TCP and UDP ports and returns
// their addresses and a pool trusting the freshly generated certificate.
func Serve(t testing.TB, h http.Handler) (tcpAddr, udpAddr string, pool *x509.CertPool) {
	t.Helper()
	return ServeTLS(t, h, &tls.Config{})
}

// ServeTLS is serve with a base TLS configuration, to which it adds the certificate.
func ServeTLS(t testing.TB, h http.Handler, conf *tls.Config, opts ...server.ServeOption) (tcpAddr, udpAddr string, pool *x509.CertPool) {
	t.Helper()

	cert, pool := SelfSignedCert(t)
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

func SelfSignedCert(t testing.TB) (tls.Certificate, *x509.CertPool) {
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

// WithSession registers and logs in a user through h, and returns h with that
// user's session cookie added to every request.
func WithSession(t testing.TB, h http.Handler) http.Handler {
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

var htmlTag = regexp.MustCompile(`<[^>]*>`)

// VisibleText drops the markup of page, so that tests depend on what it says and
// not on how it is built.
func VisibleText(page string) string {
	return strings.Join(strings.Fields(htmlTag.ReplaceAllString(page, " ")), " ")
}

// UploadForm is the multipart body of an upload of content as filename.
func UploadForm(t testing.TB, filename string, content []byte) (body *bytes.Buffer, contentType string) {
	t.Helper()
	body = &bytes.Buffer{}
	form := multipart.NewWriter(body)
	part, err := form.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	return body, form.FormDataContentType()
}

// MP3Audio is four silent MPEG-1 Layer III frames, 128 kbit/s at 44.1 kHz.
func MP3Audio() []byte {
	frame := append([]byte{0xFF, 0xFB, 0x90, 0x00}, make([]byte, 413)...)
	return bytes.Repeat(frame, 4)
}
