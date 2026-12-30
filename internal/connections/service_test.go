package connections_test

import (
	"context"
	"crypto/tls"
	"net/http"
	"testing"
	"time"

	"github.com/quic-go/quic-go/http3"

	"github.com/paulosergioamorim/networking-quic-go/internal/connections"
	"github.com/paulosergioamorim/networking-quic-go/internal/server"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/servertest"
)

func TestSamplingRecordsLoggedInConnections(t *testing.T) {
	st := servertest.NewStore(t)
	svc := connections.NewService(st.DB())
	_, udpAddr, pool := servertest.ServeTLS(t, server.New(st), &tls.Config{}, server.WithSampling(svc, 10*time.Millisecond, time.Hour))
	base := "https://" + udpAddr
	// A connection nobody logs in on, which has no one to attribute samples to.
	transport := &http3.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}
	t.Cleanup(func() { transport.Close() })
	servertest.Get(t, &http.Client{Transport: transport, Timeout: 5 * time.Second}, base+"/login")
	servertest.H3User(t, base, pool, "ana")
	userID, _, err := servertest.Accounts(st).PasswordHash(context.Background(), "ana")
	if err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		samples, err := svc.Samples(context.Background(), 100)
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

func TestSamplingDiscardsOldSamples(t *testing.T) {
	st := servertest.NewStore(t)
	svc := connections.NewService(st.DB())
	ctx := context.Background()
	userID, err := servertest.Accounts(st).CreateUser(ctx, "ana", "hash")
	if err != nil {
		t.Fatal(err)
	}
	for id, age := range map[string]time.Duration{"expired": 2 * time.Hour, "kept": 30 * time.Minute} {
		sample := connections.Sample{ConnID: id, UserID: userID, Time: time.Now().Add(-age)}
		if err := svc.AddSample(ctx, sample); err != nil {
			t.Fatal(err)
		}
	}

	servertest.ServeTLS(t, server.New(st), &tls.Config{}, server.WithSampling(svc, 10*time.Millisecond, time.Hour))

	deadline := time.Now().Add(2 * time.Second)
	for {
		samples, err := svc.Samples(ctx, 100)
		if err != nil {
			t.Fatal(err)
		}
		if len(samples) == 1 && samples[0].ConnID == "kept" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("samples: got %+v, want only the one within retention", samples)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
