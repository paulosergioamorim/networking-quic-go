package store_test

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

func TestAddSongShortData(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ctx := context.Background()

	data := "only 10 b."
	_, err = st.AddSong(ctx, store.Song{Title: "t", Artist: "a", Mime: "audio/mpeg"},
		strings.NewReader(data), int64(len(data))+5)
	if err == nil {
		t.Fatal("AddSong with fewer bytes than size: got nil error")
	}

	// A fresh database hands out rowid 1 first, so a committed song would live there.
	err = st.WithAudio(ctx, 1, func(string, io.ReadSeeker) error { return nil })
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("song 1 after failed AddSong: got err %v, want ErrNotFound", err)
	}
}
