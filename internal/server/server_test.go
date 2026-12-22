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
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/quic-go/quic-go/http3"

	"github.com/paulosergioamorim/networking-quic-go/internal/server"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

func TestAudioOverHTTP3(t *testing.T) {
	want := []byte("ID3\x04fake mp3 bytes")
	st, id := storeWithSong(t, want)

	addr, pool := serveHTTP3(t, server.New(st))

	transport := &http3.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}
	t.Cleanup(func() { transport.Close() })
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}

	resp, err := client.Get(fmt.Sprintf("https://%s/songs/%d/audio", addr, id))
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

func TestAudioRange(t *testing.T) {
	data := []byte("ID3\x04fake mp3 bytes")
	st, id := storeWithSong(t, data)

	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/songs/%d/audio", id), nil)
	req.Header.Set("Range", "bytes=4-7")
	rec := httptest.NewRecorder()
	server.New(st).ServeHTTP(rec, req)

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
	h := server.New(st)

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

// storeWithSong opens a fresh store holding a single song with the given audio.
func storeWithSong(t *testing.T, audio []byte) (*store.Store, int64) {
	t.Helper()

	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	id, err := st.AddSong(context.Background(),
		store.Song{Title: "t", Artist: "a", Mime: "audio/mpeg"},
		bytes.NewReader(audio), int64(len(audio)))
	if err != nil {
		t.Fatal(err)
	}
	return st, id
}

// serveHTTP3 serves h over QUIC on a loopback UDP port and returns its address
// and a pool trusting the server's freshly generated certificate.
func serveHTTP3(t *testing.T, h http.Handler) (string, *x509.CertPool) {
	t.Helper()

	cert, pool := selfSignedCert(t)
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http3.Server{
		Handler:   h,
		TLSConfig: http3.ConfigureTLSConfig(&tls.Config{Certificates: []tls.Certificate{cert}}),
	}
	go srv.Serve(conn)
	t.Cleanup(func() {
		srv.Close()
		conn.Close()
	})
	return conn.LocalAddr().String(), pool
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
