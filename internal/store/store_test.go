package store_test

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/server/servertest"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

// storeWithUser returns a fresh store holding one user, and that user's id.
func storeWithUser(t *testing.T) (*store.Store, int64) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	id, err := servertest.Accounts(st).CreateUser(context.Background(), "ana", "hash")
	if err != nil {
		t.Fatal(err)
	}
	return st, id
}

func TestReopenKeepsSongs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	ctx := context.Background()
	want := "ID3\x04fake mp3 bytes"

	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	id, _, err := st.AddSong(ctx, store.Song{Title: "t", Artist: "a", Mime: "audio/mpeg"},
		strings.NewReader(want), int64(len(want)))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	st, err = store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	var got []byte
	err = st.WithAudio(ctx, id, func(_ string, _ []byte, audio io.ReadSeeker) error {
		got, err = io.ReadAll(audio)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatalf("audio after reopen: got %q, want %q", got, want)
	}
}
