package store_test

import (
	"context"
	"strings"
	"testing"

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
