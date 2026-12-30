package importer_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/importer"
	"github.com/paulosergioamorim/networking-quic-go/internal/mp3"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/servertest"
	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

func TestDirAddsEachMP3(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "tagged.mp3", id3v23(map[string]string{"TIT2": "Song Title", "TPE1": "The Artist"}))
	writeFile(t, dir, "Untagged Name.mp3", mp3Frames)

	got := map[string]string{}
	for _, s := range importDir(t, dir) {
		got[s.Title] = s.Artist
	}
	want := map[string]string{"Song Title": "The Artist", "Untagged Name": ""}
	if !maps.Equal(got, want) {
		t.Fatalf("songs after import: got %v, want %v", got, want)
	}
}

func TestDirRecordsDuration(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "long.mp3", bytes.Repeat(mp3Frames, 100))
	writeFile(t, dir, "short.mp3", bytes.Repeat(mp3Frames, 50))

	got := map[string]int64{}
	for _, s := range importDir(t, dir) {
		got[s.Title] = s.Duration.Milliseconds()
	}
	// Each frame holds 1152 samples at 44.1 kHz: 100 frames = 2.6122 s, 50 = 1.3061 s.
	want := map[string]int64{"long": 2612, "short": 1306}
	if !maps.Equal(got, want) {
		t.Fatalf("durations in ms: got %v, want %v", got, want)
	}
}

func TestDirSkipsNonMP3(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "good.mp3", mp3Frames)
	writeFile(t, dir, "fake.mp3", []byte("just some text, no audio here"))

	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ctx := context.Background()

	report, err := importer.Dir(ctx, servertest.Songs(st), dir)
	if err != nil {
		t.Fatalf("Dir with a non-MP3 file: got err %v, want it skipped", err)
	}
	if report.Added != 1 || len(report.Skipped) != 1 ||
		filepath.Base(report.Skipped[0].Path) != "fake.mp3" || !errors.Is(report.Skipped[0].Err, mp3.ErrNotMP3) {
		t.Fatalf("got report %+v, want 1 added and fake.mp3 skipped with ErrNotMP3", report)
	}

	songs, err := servertest.Songs(st).Page(ctx, songs.ByTitle, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(songs) != 1 || songs[0].Title != "good" {
		t.Fatalf("got songs %+v, want only good", songs)
	}
}

func TestDirReportsExistingSongs(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "song.mp3", mp3Frames)
	writeFile(t, dir, "copy.mp3", mp3Frames)

	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ctx := context.Background()

	report, err := importer.Dir(ctx, servertest.Songs(st), dir)
	if err != nil {
		t.Fatal(err)
	}
	if report.Added != 1 || report.Existing != 1 {
		t.Fatalf("got report %+v, want 1 added and 1 existing", report)
	}

	report, err = importer.Dir(ctx, servertest.Songs(st), dir)
	if err != nil {
		t.Fatal(err)
	}
	if report.Added != 0 || report.Existing != 2 {
		t.Fatalf("reimport: got report %+v, want 0 added and 2 existing", report)
	}
}

// importDir imports dir into a fresh store and returns the resulting catalog.
func importDir(t *testing.T, dir string) []songs.Song {
	t.Helper()

	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ctx := context.Background()

	if _, err := importer.Dir(ctx, servertest.Songs(st), dir); err != nil {
		t.Fatal(err)
	}
	songs, err := servertest.Songs(st).Page(ctx, songs.ByTitle, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	return songs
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
