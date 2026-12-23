package server_test

import (
	"context"
	"crypto/tls"
	"net/http"
	"testing"
	"time"

	"github.com/quic-go/quic-go/http3"

	"github.com/paulosergioamorim/networking-quic-go/internal/server"
)

func TestSamplingRecordsLoggedInConnections(t *testing.T) {
	st := newStore(t)
	_, udpAddr, pool := serveTLS(t, server.New(st), &tls.Config{}, server.WithSampling(st, 10*time.Millisecond))
	base := "https://" + udpAddr
	// A connection nobody logs in on, which has no one to attribute samples to.
	transport := &http3.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}
	t.Cleanup(func() { transport.Close() })
	get(t, &http.Client{Transport: transport, Timeout: 5 * time.Second}, base+"/login")
	h3User(t, base, pool, "ana")
	userID, _, err := st.PasswordHash(context.Background(), "ana")
	if err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		samples, err := st.ConnSamples(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if len(samples) > 0 {
			// Both connections have been open since before the first sample.
			for _, s := range samples {
				if s.UserID != userID || s.ConnID != samples[0].ConnID ||
					s.SmoothedRTT <= 0 || s.BytesSent == 0 || s.BytesReceived == 0 {
					t.Fatalf("samples: got %+v, want only ana's connection, measured", samples)
				}
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("no sample recorded")
		}
		time.Sleep(20 * time.Millisecond)
	}
}
