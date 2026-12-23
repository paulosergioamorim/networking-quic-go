// Package upload receives an audio file, inspects it and adds it to the catalog.
package upload

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/dhowden/tag"

	"github.com/paulosergioamorim/networking-quic-go/internal/mp3"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

const (
	maxTitleLen  = 200
	maxArtistLen = 200
)

var (
	ErrTitleTooLong  = errors.New("title too long")
	ErrArtistTooLong = errors.New("artist too long")
)

// Inspect describes the MP3 in f: its duration, and the title and artist of its
// tags, with the name of filename standing in for a missing title. Content that
// is not an MP3 yields mp3.ErrNotMP3.
func Inspect(f io.ReadSeeker, filename string) (store.Song, error) {
	// The content is validated before the tags are read: the tag reader fails on
	// files shorter than an ID3v1 tag instead of reporting no tags.
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return store.Song{}, err
	}
	duration, err := mp3.Duration(f)
	if err != nil {
		return store.Song{}, err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return store.Song{}, err
	}
	song := store.Song{Mime: "audio/mpeg", Duration: duration}
	m, err := tag.ReadFrom(f)
	switch {
	case err == nil:
		song.Title, song.Artist = m.Title(), m.Artist()
	case !errors.Is(err, tag.ErrNoTagsFound):
		return store.Song{}, fmt.Errorf("read tags: %w", err)
	}
	if song.Title == "" {
		base := filepath.Base(filename)
		song.Title = strings.TrimSuffix(base, filepath.Ext(base))
	}
	return song, nil
}

// File is a received MP3, spooled to disk and not yet in the catalog. It is
// spooled so that it is inspected before anything is written, and because the
// store needs the size up front to reserve the blob.
type File struct {
	tmp  *os.File
	size int64
	song store.Song
}

// Receive spools and inspects the MP3 read from r. The caller must Close the
// File. Content that is not an MP3 yields mp3.ErrNotMP3.
func Receive(filename string, r io.Reader) (_ *File, err error) {
	tmp, err := os.CreateTemp("", "upload-*.mp3")
	if err != nil {
		return nil, fmt.Errorf("create spool file: %w", err)
	}
	f := &File{tmp: tmp}
	defer func() {
		if err != nil {
			f.Close()
		}
	}()

	if f.size, err = io.Copy(tmp, r); err != nil {
		return nil, fmt.Errorf("spool %q: %w", filename, err)
	}
	if f.song, err = Inspect(tmp, filename); err != nil {
		return nil, fmt.Errorf("inspect %q: %w", filename, err)
	}
	return f, nil
}

func ValidateTitle(title string) error {
	if utf8.RuneCountInString(title) > maxTitleLen {
		return ErrTitleTooLong
	}
	return nil
}

func ValidateArtist(artist string) error {
	if utf8.RuneCountInString(artist) > maxArtistLen {
		return ErrArtistTooLong
	}
	return nil
}

// Add stores f in the catalog. A title or artist that is not blank takes the
// place of the one read from the file, and userID is recorded as the uploader. As with store.AddSong, audio the catalog
// already holds is left as it is: Add returns that song's id and added false.
func (f *File) Add(ctx context.Context, st *store.Store, userID int64, title, artist string, opts ...store.AddOption) (id int64, added bool, err error) {
	song := f.song
	song.UploadedBy = userID
	title = strings.TrimSpace(title)
	if err := ValidateTitle(title); err != nil {
		return 0, false, err
	}
	if title != "" {
		song.Title = title
	}
	artist = strings.TrimSpace(artist)
	if err := ValidateArtist(artist); err != nil {
		return 0, false, err
	}
	if artist != "" {
		song.Artist = artist
	}
	if _, err := f.tmp.Seek(0, io.SeekStart); err != nil {
		return 0, false, fmt.Errorf("rewind spool file: %w", err)
	}
	return st.AddSong(ctx, song, f.tmp, f.size, opts...)
}

// Close removes the spool file.
func (f *File) Close() error {
	return errors.Join(f.tmp.Close(), os.Remove(f.tmp.Name()))
}
