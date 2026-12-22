package server_test

import (
	"crypto/tls"
	"io"
	"net/http"
	"regexp"
	"testing"
	"time"

	"github.com/quic-go/quic-go/http3"

	"github.com/paulosergioamorim/networking-quic-go/internal/server"
)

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

	// A zero RTT would mean the page did not read it from the connection.
	rtt := regexp.MustCompile(`<dt>RTT</dt>\s*<dd>(\d+\.\d{2}) ms</dd>`).FindSubmatch(body)
	if resp.StatusCode != http.StatusOK || rtt == nil || string(rtt[1]) == "0.00" {
		t.Fatalf("GET /stats: got %d, want 200 with a non-zero RTT:\n%s", resp.StatusCode, body)
	}
}
