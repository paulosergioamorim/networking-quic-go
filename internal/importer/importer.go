package importer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/dhowden/tag"

	"github.com/paulosergioamorim/networking-quic-go/internal/mp3"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

type Report struct {
	Added    int
	Existing int // files whose audio the catalog already held
	Skipped  []Skip
}

// Skip is a file left out of the catalog, and why.
type Skip struct {
	Path string
	Err  error
}

// Dir adds every .mp3 file directly inside dir to the catalog.
func Dir(ctx context.Context, st *store.Store, dir string) (Report, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return Report{}, fmt.Errorf("import %s: %w", dir, err)
	}
	var report Report
	for _, e := range entries {
		if !e.Type().IsRegular() || !strings.EqualFold(filepath.Ext(e.Name()), ".mp3") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		added, err := importFile(ctx, st, path)
		switch {
		case errors.Is(err, mp3.ErrNotMP3):
			report.Skipped = append(report.Skipped, Skip{Path: path, Err: err})
		case err != nil:
			return report, fmt.Errorf("import %s: %w", path, err)
		case added:
			report.Added++
		default:
			report.Existing++
		}
	}
	return report, nil
}

func importFile(ctx context.Context, st *store.Store, path string) (added bool, err error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return false, err
	}

	// Validate the content before reading tags: the tag reader fails on
	// files shorter than an ID3v1 tag instead of reporting no tags.
	duration, err := mp3.Duration(f)
	if err != nil {
		return false, err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return false, err
	}
	song, err := metadata(f, path)
	if err != nil {
		return false, err
	}
	song.Duration = duration
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return false, err
	}
	_, added, err = st.AddSong(ctx, song, f, info.Size())
	return added, err
}

// metadata reads title and artist from the file's tags, falling back to the
// file name for a missing title.
func metadata(r io.ReadSeeker, path string) (store.Song, error) {
	song := store.Song{Mime: "audio/mpeg"}
	m, err := tag.ReadFrom(r)
	switch {
	case err == nil:
		song.Title, song.Artist = m.Title(), m.Artist()
	case !errors.Is(err, tag.ErrNoTagsFound):
		return store.Song{}, fmt.Errorf("read tags: %w", err)
	}
	if song.Title == "" {
		song.Title = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	return song, nil
}
