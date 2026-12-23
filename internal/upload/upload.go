// Package upload receives an audio file, inspects it and adds it to the catalog.
package upload

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/paulosergioamorim/networking-quic-go/internal/mp3"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

// Add stores the MP3 read from r, titled after filename. Content that is not an
// MP3 yields mp3.ErrNotMP3.
//
// The audio is spooled to disk first: it is inspected before anything is
// written, and the store needs the size up front to reserve the blob.
func Add(ctx context.Context, st *store.Store, filename string, r io.Reader) error {
	tmp, err := os.CreateTemp("", "upload-*.mp3")
	if err != nil {
		return fmt.Errorf("create spool file: %w", err)
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()

	size, err := io.Copy(tmp, r)
	if err != nil {
		return fmt.Errorf("spool %q: %w", filename, err)
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("rewind spool file: %w", err)
	}
	duration, err := mp3.Duration(tmp)
	if err != nil {
		return fmt.Errorf("inspect %q: %w", filename, err)
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("rewind spool file: %w", err)
	}
	song := store.Song{
		Title:    strings.TrimSuffix(filename, filepath.Ext(filename)),
		Mime:     "audio/mpeg",
		Duration: duration,
	}
	_, _, err = st.AddSong(ctx, song, tmp, size)
	return err
}
