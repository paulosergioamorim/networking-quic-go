package connections_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/connections"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/servertest"
)

// serviceWithUser returns the service over a fresh database holding one user, and
// that user's id.
func serviceWithUser(t *testing.T) (*connections.Service, int64) {
	t.Helper()
	st := servertest.NewStore(t)
	id, err := servertest.Accounts(st).CreateUser(context.Background(), "ana", "hash")
	if err != nil {
		t.Fatal(err)
	}
	return connections.NewService(st.DB()), id
}

func TestAddSample(t *testing.T) {
	svc, userID := serviceWithUser(t)
	ctx := context.Background()
	// Every value differs, so that two swapped columns do not go unnoticed.
	want := connections.Sample{
		ConnID:          "c1",
		UserID:          userID,
		Time:            time.Unix(1_800_000_000, 0),
		MinRTT:          1001 * time.Microsecond,
		LatestRTT:       1002 * time.Microsecond,
		SmoothedRTT:     1003 * time.Microsecond,
		RTTVar:          1004 * time.Microsecond,
		BytesSent:       11,
		BytesReceived:   12,
		BytesLost:       13,
		PacketsSent:     14,
		PacketsReceived: 15,
		PacketsLost:     16,
	}

	if err := svc.AddSample(ctx, want); err != nil {
		t.Fatal(err)
	}

	got, err := svc.Samples(ctx, 100)
	if err != nil || !slices.Equal(got, []connections.Sample{want}) {
		t.Fatalf("Samples: got %+v, err %v; want %+v", got, err, want)
	}
}

func TestDeleteSamplesBefore(t *testing.T) {
	svc, userID := serviceWithUser(t)
	ctx := context.Background()
	cutoff := time.Unix(1_800_000_000, 0)
	for id, at := range map[string]time.Time{
		"older":  cutoff.Add(-time.Second),
		"cutoff": cutoff,
		"newer":  cutoff.Add(time.Second),
	} {
		if err := svc.AddSample(ctx, connections.Sample{ConnID: id, UserID: userID, Time: at}); err != nil {
			t.Fatal(err)
		}
	}

	if err := svc.DeleteSamplesBefore(ctx, cutoff); err != nil {
		t.Fatal(err)
	}

	samples, err := svc.Samples(ctx, 100)
	if err != nil {
		t.Fatal(err)
	}
	var left []string
	for _, s := range samples {
		left = append(left, s.ConnID)
	}
	slices.Sort(left)
	if want := []string{"cutoff", "newer"}; !slices.Equal(left, want) {
		t.Fatalf("samples left: %v, want %v", left, want)
	}
}

// Time is kept to the second, so a short sampling interval repeats it.
func TestAddSampleWithinTheSameSecond(t *testing.T) {
	svc, userID := serviceWithUser(t)
	ctx := context.Background()
	at := time.Unix(1_800_000_000, 0)

	for _, sent := range []uint64{1, 2} {
		sample := connections.Sample{ConnID: "c1", UserID: userID, Time: at, BytesSent: sent}
		if err := svc.AddSample(ctx, sample); err != nil {
			t.Fatal(err)
		}
	}

	samples, err := svc.Samples(ctx, 100)
	if err != nil || len(samples) != 1 || samples[0].BytesSent != 2 {
		t.Fatalf("Samples: got %+v, err %v; want only the second sample", samples, err)
	}
}

func TestSamplesReturnsTheNewestFirst(t *testing.T) {
	svc, userID := serviceWithUser(t)
	ctx := context.Background()
	at := time.Unix(1_800_000_000, 0)
	// Recorded out of order, so that insertion order does not pass for time order.
	for _, offset := range []int{2, 1, 3} {
		sample := connections.Sample{ConnID: "c1", UserID: userID, Time: at.Add(time.Duration(offset) * time.Second)}
		if err := svc.AddSample(ctx, sample); err != nil {
			t.Fatal(err)
		}
	}

	samples, err := svc.Samples(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	var offsets []int
	for _, s := range samples {
		offsets = append(offsets, int(s.Time.Sub(at)/time.Second))
	}
	if want := []int{3, 2}; !slices.Equal(offsets, want) {
		t.Fatalf("Samples(2): got seconds %v, want %v", offsets, want)
	}
}
