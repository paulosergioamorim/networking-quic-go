package store_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

func TestAddConnSample(t *testing.T) {
	st, userID := storeWithUser(t)
	ctx := context.Background()
	// Every value differs, so that two swapped columns do not go unnoticed.
	want := store.ConnSample{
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

	if err := st.AddConnSample(ctx, want); err != nil {
		t.Fatal(err)
	}

	got, err := st.ConnSamples(ctx, 100)
	if err != nil || !slices.Equal(got, []store.ConnSample{want}) {
		t.Fatalf("ConnSamples: got %+v, err %v; want %+v", got, err, want)
	}
}

func TestDeleteConnSamplesBefore(t *testing.T) {
	st, userID := storeWithUser(t)
	ctx := context.Background()
	cutoff := time.Unix(1_800_000_000, 0)
	for id, at := range map[string]time.Time{
		"older":  cutoff.Add(-time.Second),
		"cutoff": cutoff,
		"newer":  cutoff.Add(time.Second),
	} {
		if err := st.AddConnSample(ctx, store.ConnSample{ConnID: id, UserID: userID, Time: at}); err != nil {
			t.Fatal(err)
		}
	}

	if err := st.DeleteConnSamplesBefore(ctx, cutoff); err != nil {
		t.Fatal(err)
	}

	samples, err := st.ConnSamples(ctx, 100)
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
func TestAddConnSampleWithinTheSameSecond(t *testing.T) {
	st, userID := storeWithUser(t)
	ctx := context.Background()
	at := time.Unix(1_800_000_000, 0)

	for _, sent := range []uint64{1, 2} {
		sample := store.ConnSample{ConnID: "c1", UserID: userID, Time: at, BytesSent: sent}
		if err := st.AddConnSample(ctx, sample); err != nil {
			t.Fatal(err)
		}
	}

	samples, err := st.ConnSamples(ctx, 100)
	if err != nil || len(samples) != 1 || samples[0].BytesSent != 2 {
		t.Fatalf("ConnSamples: got %+v, err %v; want only the second sample", samples, err)
	}
}

func TestConnSamplesReturnsTheNewestFirst(t *testing.T) {
	st, userID := storeWithUser(t)
	ctx := context.Background()
	at := time.Unix(1_800_000_000, 0)
	// Recorded out of order, so that insertion order does not pass for time order.
	for _, offset := range []int{2, 1, 3} {
		sample := store.ConnSample{ConnID: "c1", UserID: userID, Time: at.Add(time.Duration(offset) * time.Second)}
		if err := st.AddConnSample(ctx, sample); err != nil {
			t.Fatal(err)
		}
	}

	samples, err := st.ConnSamples(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	var offsets []int
	for _, s := range samples {
		offsets = append(offsets, int(s.Time.Sub(at)/time.Second))
	}
	if want := []int{3, 2}; !slices.Equal(offsets, want) {
		t.Fatalf("ConnSamples(2): got seconds %v, want %v", offsets, want)
	}
}
