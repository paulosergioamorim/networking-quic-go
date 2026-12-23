package store_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

func TestDuplicateDoesNotCountAgainstQuota(t *testing.T) {
	st, userID := storeWithUser(t)
	ctx := context.Background()
	const audio = "some audio"
	song := store.Song{Title: "t", Mime: "audio/mpeg", UploadedBy: userID}
	add := func() (int64, bool, error) {
		return st.AddSong(ctx, song, strings.NewReader(audio), int64(len(audio)), store.WithinQuota(int64(len(audio))))
	}

	first, _, err := add()
	if err != nil {
		t.Fatal(err)
	}
	again, added, err := add()

	if err != nil || added || again != first {
		t.Fatalf("re-add with the quota full: got id %d added %t err %v, want id %d, false, nil", again, added, err, first)
	}
}

func TestConcurrentUploadsStayWithinQuota(t *testing.T) {
	st, userID := storeWithUser(t)
	ctx := context.Background()
	const uploads = 8
	const size = int64(len("audio 0"))

	start := make(chan struct{})
	errs := make(chan error, uploads)
	for i := range uploads {
		go func() {
			<-start
			song := store.Song{Title: "t", Mime: "audio/mpeg", UploadedBy: userID}
			audio := fmt.Sprintf("audio %d", i)
			_, _, err := st.AddSong(ctx, song, slowReader{strings.NewReader(audio)}, size, store.WithinQuota(size))
			errs <- err
		}()
	}
	close(start)

	var added, rejected int
	for range uploads {
		switch err := <-errs; {
		case err == nil:
			added++
		case errors.Is(err, store.ErrQuotaExceeded):
			rejected++
		default:
			t.Fatal(err)
		}
	}
	if added != 1 || rejected != uploads-1 {
		t.Fatalf("with room for one of %d uploads: %d added and %d rejected", uploads, added, rejected)
	}
}

// slowReader keeps an upload in progress long enough for the others to overlap it.
type slowReader struct{ r io.Reader }

func (s slowReader) Read(p []byte) (int, error) {
	time.Sleep(20 * time.Millisecond)
	return s.r.Read(p)
}
