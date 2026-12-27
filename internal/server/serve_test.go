package server_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/quic-go/quic-go/http3"

	"github.com/paulosergioamorim/networking-quic-go/internal/server"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/servertest"
)

func TestAudioOverHTTP3(t *testing.T) {
	want := []byte("ID3\x04fake mp3 bytes")
	st, id := servertest.StoreWithSong(t, want)

	_, udpAddr, pool := servertest.Serve(t, servertest.WithSession(t, server.New(st)))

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
	st, _ := servertest.StoreWithSong(t, []byte("ID3\x04fake mp3 bytes"))
	_, udpAddr, pool := servertest.Serve(t, server.New(st))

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

func TestServeWritesTLSKeyLog(t *testing.T) {
	st, id := servertest.StoreWithSong(t, []byte("ID3\x04fake mp3 bytes"))
	var keyLog syncBuffer
	tcpAddr, udpAddr, pool := servertest.ServeTLS(t, servertest.WithSession(t, server.New(st)), &tls.Config{KeyLogWriter: &keyLog})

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
	st, id := servertest.StoreWithSong(t, []byte("ID3\x04fake mp3 bytes"))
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
	_, udpAddr, pool := servertest.Serve(t, servertest.WithSession(t, server.New(st)))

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

// A transport that fails takes the other one down, and both outcomes are reported.
func TestServeReportsBothTransportsWhenOneFails(t *testing.T) {
	cert, _ := servertest.SelfSignedCert(t)
	conf := &tls.Config{Certificates: []tls.Certificate{cert}}
	tcp, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	udp, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	tcp.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err = server.Serve(ctx, tcp, udp, conf, http.NotFoundHandler())

	if !errors.Is(err, net.ErrClosed) || !errors.Is(err, http.ErrServerClosed) {
		t.Errorf("Serve with a closed TCP listener: got %v, want the TCP failure and the HTTP/3 shutdown", err)
	}
}

// Without these, a client that sends its headers slowly, or nothing at all,
// holds a connection for as long as it likes. QUIC has an idle timeout of its own.
func TestServeDropsStalledTCPConnections(t *testing.T) {
	tcpAddr, _, pool := servertest.ServeTLS(t, http.NotFoundHandler(), &tls.Config{},
		server.WithTCPTimeouts(200*time.Millisecond, 200*time.Millisecond))

	for _, tt := range []struct{ name, sent string }{
		{"nothing sent", ""},
		{"headers cut short", "GET / HTTP/1.1\r\nHost: x\r\n"},
		{"idle after a request", "GET / HTTP/1.1\r\nHost: x\r\n\r\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			conn, err := tls.Dial("tcp", tcpAddr, &tls.Config{RootCAs: pool, NextProtos: []string{"http/1.1"}})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()
			if _, err := io.WriteString(conn, tt.sent); err != nil {
				t.Fatal(err)
			}

			if err := conn.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
				t.Fatal(err)
			}
			// Reads to the end, which comes only if the server closes.
			if _, err := io.ReadAll(conn); err != nil {
				t.Fatalf("connection still open: %v", err)
			}
		})
	}
}
