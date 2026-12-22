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

// Dir adds every .mp3 file directly inside dir to the catalog.
func Dir(ctx context.Context, st *store.Store, dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("import %s: %w", dir, err)
	}
	for _, e := range entries {
		if !e.Type().IsRegular() || !strings.EqualFold(filepath.Ext(e.Name()), ".mp3") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		if err := importFile(ctx, st, path); err != nil {
			return fmt.Errorf("import %s: %w", path, err)
		}
	}
	return nil
}

func importFile(ctx context.Context, st *store.Store, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}

	song, err := metadata(f, path)
	if err != nil {
		return err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if song.Duration, err = mp3.Duration(f); err != nil {
		return err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	_, err = st.AddSong(ctx, song, f, info.Size())
	return err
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
