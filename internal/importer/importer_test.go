package importer_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/importer"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

func TestDirAddsEachMP3(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "tagged.mp3", id3v23(map[string]string{"TIT2": "Song Title", "TPE1": "The Artist"}))
	writeFile(t, dir, "Untagged Name.mp3", mp3Frames)

	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ctx := context.Background()

	if err := importer.Dir(ctx, st, dir); err != nil {
		t.Fatal(err)
	}

	songs, err := st.Songs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, s := range songs {
		got[s.Title] = s.Artist
	}
	want := map[string]string{"Song Title": "The Artist", "Untagged Name": ""}
	if !maps.Equal(got, want) {
		t.Fatalf("songs after import: got %v, want %v", got, want)
	}
}

// mp3Frames stands in for audio: a frame header (MPEG-1 Layer III, 128 kbit/s,
// 44.1 kHz) followed by padding. Tag reading does not decode it.
var mp3Frames = append([]byte{0xFF, 0xFB, 0x90, 0x64}, make([]byte, 413)...)

// id3v23 builds an ID3v2.3 tag holding Latin-1 text frames, followed by mp3Frames.
func id3v23(frames map[string]string) []byte {
	var body bytes.Buffer
	for id, text := range frames {
		body.WriteString(id)
		binary.Write(&body, binary.BigEndian, uint32(1+len(text)))
		body.Write([]byte{0, 0, 0}) // frame flags, then the ISO-8859-1 encoding byte
		body.WriteString(text)
	}
	n := body.Len()
	// The tag size is a 28-bit "syncsafe" integer: 7 bits per byte (ID3v2.3, section 3.1).
	header := []byte{'I', 'D', '3', 3, 0, 0, byte(n >> 21 & 0x7F), byte(n >> 14 & 0x7F), byte(n >> 7 & 0x7F), byte(n & 0x7F)}
	return append(append(header, body.Bytes()...), mp3Frames...)
}

func writeFile(t *testing.T, dir, name string, data []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
		t.Fatal(err)
	}
}
