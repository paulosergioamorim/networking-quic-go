package server_test

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/quic-go/quic-go/http3"

	"github.com/paulosergioamorim/networking-quic-go/internal/server"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/servertest"
)

// logLines receives each record slog writes, which it does in a single Write.
type logLines chan []byte

func (l logLines) Write(p []byte) (int, error) {
	l <- append([]byte(nil), p...)
	return len(p), nil
}

func TestServeLogsEachRequest(t *testing.T) {
	lines := make(logLines, 16)
	// SetDefault also takes over the log package, which restoring slog alone would not undo.
	previous, output, flags := slog.Default(), log.Writer(), log.Flags()
	slog.SetDefault(slog.New(slog.NewJSONHandler(lines, nil)))
	t.Cleanup(func() {
		slog.SetDefault(previous)
		log.SetOutput(output)
		log.SetFlags(flags)
	})

	mux := http.NewServeMux()
	mux.HandleFunc("GET /ok", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "fine") })
	mux.HandleFunc("POST /made", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusCreated) })
	tcpAddr, udpAddr, pool := servertest.Serve(t, mux)

	h3 := &http3.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}
	t.Cleanup(func() { h3.Close() })
	h2 := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}, ForceAttemptHTTP2: true}
	t.Cleanup(h2.CloseIdleConnections)

	requests := []struct {
		transport            http.RoundTripper
		addr, method, target string
		path, proto          string
		status               int
	}{
		{h3, udpAddr, http.MethodGet, "/ok?secret=1", "/ok", "HTTP/3.0", http.StatusOK},
		{h3, udpAddr, http.MethodPost, "/made", "/made", "HTTP/3.0", http.StatusCreated},
		{h2, tcpAddr, http.MethodGet, "/missing", "/missing", "HTTP/2.0", http.StatusNotFound},
	}
	// Other records share the output, such as quic-go's warning, sent through the log
	// package, when the kernel caps its UDP buffers. This one stands in for it.
	log.Print("not a request")

	for _, want := range requests {
		req, err := http.NewRequest(want.method, "https://"+want.addr+want.target, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := (&http.Client{Transport: want.transport, Timeout: 5 * time.Second}).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()

		var got struct {
			Msg, Method, Path, Proto, Remote string
			Status                           int
			Duration                         *int64
		}
		timeout := time.After(2 * time.Second)
		for got.Msg != "request" {
			select {
			case line := <-lines:
				if err := json.Unmarshal(line, &got); err != nil {
					t.Fatal(err)
				}
			case <-timeout:
				t.Fatalf("%s %s over %s: nothing logged", want.method, want.target, want.proto)
			}
		}
		if got.Method != want.method || got.Path != want.path || got.Proto != want.proto ||
			got.Status != want.status || got.Remote == "" || got.Duration == nil {
			t.Errorf("%s %s: logged %+v, want %+v", want.method, want.target, got, want)
		}
	}
}

func TestTCPAdvertisesHTTP3(t *testing.T) {
	st, id := servertest.StoreWithSong(t, []byte("ID3\x04fake mp3 bytes"))

	tcpAddr, udpAddr, pool := servertest.Serve(t, servertest.WithSession(t, server.New(st)))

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
