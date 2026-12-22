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

func TestReopenKeepsSongs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	ctx := context.Background()
	want := "ID3\x04fake mp3 bytes"

	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	id, err := st.AddSong(ctx, store.Song{Title: "t", Artist: "a", Mime: "audio/mpeg"},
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
	err = st.WithAudio(ctx, id, func(_ string, audio io.ReadSeeker) error {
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
