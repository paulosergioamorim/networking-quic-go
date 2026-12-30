// Package uploads brings MP3 files into the catalog, sent by users or imported
// from a directory.
package uploads

import (
	"errors"
	"io"

	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
)

// Limits of what a user types, in code points.
const (
	maxTitleLen  = 200
	maxArtistLen = 200
)

var (
	ErrTitleTooLong  = errors.New("title too long")
	ErrArtistTooLong = errors.New("artist too long")
)

// File is an audio file on its way to the catalog.
type File struct {
	Content io.ReadSeeker
	Size    int64
	Name    string
	// Title and Artist, unless blank, take the place of the ones in the file.
	Title, Artist string
}

// Result is what became of a File.
type Result struct {
	Song  songs.Song // as the catalog holds it
	Added bool       // false if it was there already
}

// Report is what became of the files of a directory.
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
