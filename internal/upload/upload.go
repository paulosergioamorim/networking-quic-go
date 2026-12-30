// Package upload receives an audio file, inspects it and adds it to the catalog.
package upload

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/dhowden/tag"

	"github.com/paulosergioamorim/networking-quic-go/internal/mp3"
	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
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
func Inspect(f io.ReadSeeker, filename string) (songs.Song, error) {
	// The content is validated before the tags are read: the tag reader fails on
	// files shorter than an ID3v1 tag instead of reporting no tags.
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return songs.Song{}, err
	}
	duration, err := mp3.Duration(f)
	if err != nil {
		return songs.Song{}, err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return songs.Song{}, err
	}
	song := songs.Song{Mime: "audio/mpeg", Duration: duration}
	m, err := tag.ReadFrom(f)
	switch {
	case err == nil:
		song.Title, song.Artist = m.Title(), m.Artist()
	case !errors.Is(err, tag.ErrNoTagsFound):
		return songs.Song{}, fmt.Errorf("read tags: %w", err)
	}
	if song.Title == "" {
		base := filepath.Base(filename)
		song.Title = strings.TrimSuffix(base, filepath.Ext(base))
	}
	return song, nil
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

// Add inspects the MP3 of size bytes in f and stores it in the catalog. A title
// or artist that is not blank takes the place of the one read from the file, and
// userID is recorded as the uploader. Content that is not an MP3 yields
// mp3.ErrNotMP3. As with songs.Service.Add, audio the catalog already holds is left
// as it is: Add returns that song's id and added false.
func Add(ctx context.Context, catalog *songs.Service, f io.ReadSeeker, size int64, filename string, userID int64, title, artist string, opts ...songs.AddOption) (id int64, added bool, err error) {
	song, err := Inspect(f, filename)
	if err != nil {
		return 0, false, fmt.Errorf("inspect %q: %w", filename, err)
	}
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
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return 0, false, fmt.Errorf("rewind %q: %w", filename, err)
	}
	return catalog.Add(ctx, song, f, size, opts...)
}
