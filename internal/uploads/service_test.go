package uploads_test

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/paulosergioamorim/networking-quic-go/internal/mp3"
	"github.com/paulosergioamorim/networking-quic-go/internal/server/servertest"
	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
	"github.com/paulosergioamorim/networking-quic-go/internal/uploads"
)

func newService(st *store.Store) *uploads.Service {
	return uploads.NewService(servertest.Songs(st), 1<<20)
}

func TestUploadLimitsTitleAndArtist(t *testing.T) {
	// Counted in code points: each "á" takes two bytes.
	longest := strings.Repeat("á", 200)
	for _, tt := range []struct {
		name, title, artist string
		err                 error
	}{
		{"longest allowed", longest, longest, nil},
		{"title too long", longest + "á", "", uploads.ErrTitleTooLong},
		{"artist too long", "", longest + "á", uploads.ErrArtistTooLong},
		{"spaces around do not count", " " + longest + " ", " " + longest + " ", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			st := servertest.NewStore(t)
			ctx := context.Background()
			userID, err := servertest.Accounts(st).CreateUser(ctx, "ana", "hash")
			if err != nil {
				t.Fatal(err)
			}
			result, err := newService(st).Upload(ctx, userID, uploads.File{
				Content: bytes.NewReader(mp3Frames), Size: int64(len(mp3Frames)), Name: "a.mp3", Title: tt.title, Artist: tt.artist,
			})
			if !errors.Is(err, tt.err) {
				t.Fatalf("Upload: got err %v, want %v", err, tt.err)
			}
			if tt.err == nil {
				if result.Song.Title != longest || result.Song.Artist != longest {
					t.Fatalf("Upload: got %+v, want the title and artist as given", result.Song)
				}
				return
			}
			if n, err := servertest.Songs(st).Count(ctx); err != nil || n != 0 {
				t.Fatalf("songs after a rejected upload: got %d, err %v; want none", n, err)
			}
		})
	}
}

func TestImportDirAddsEachMP3(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "tagged.mp3", append(id3Tag(map[string]string{"TIT2": "Song Title", "TPE1": "The Artist"}), mp3Frames...))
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

func TestImportDirRecordsDuration(t *testing.T) {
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

func TestImportDirSkipsNonMP3(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "good.mp3", mp3Frames)
	writeFile(t, dir, "fake.mp3", []byte("just some text, no audio here"))

	st := servertest.NewStore(t)
	svc := newService(st)
	ctx := context.Background()

	report, err := svc.ImportDir(ctx, dir)
	if err != nil {
		t.Fatalf("ImportDir with a non-MP3 file: got err %v, want it skipped", err)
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

func TestImportDirReportsExistingSongs(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "song.mp3", mp3Frames)
	writeFile(t, dir, "copy.mp3", mp3Frames)

	st := servertest.NewStore(t)
	svc := newService(st)
	ctx := context.Background()

	report, err := svc.ImportDir(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if report.Added != 1 || report.Existing != 1 {
		t.Fatalf("got report %+v, want 1 added and 1 existing", report)
	}

	report, err = svc.ImportDir(ctx, dir)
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

	st := servertest.NewStore(t)
	svc := newService(st)
	ctx := context.Background()

	if _, err := svc.ImportDir(ctx, dir); err != nil {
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

func writeFile(t *testing.T, dir, name string, data []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
		t.Fatal(err)
	}
}
