// Package songs is the catalog: the songs every user uploads and listens to.
package songs

import (
	"errors"
	"time"
)

type Song struct {
	ID         int64 // set by the store; ignored by Add
	Title      string
	Artist     string
	Mime       string
	Duration   time.Duration
	UploadedBy int64 // user id; 0 if imported from the command line
}

// Sort is an order of the catalog.
type Sort string

const (
	ByTitle  Sort = "title"
	ByArtist Sort = "artist"
)

// ParseSort is the order named name, by title unless by artist.
func ParseSort(name string) Sort {
	if Sort(name) == ByArtist {
		return ByArtist
	}
	return ByTitle
}

// ErrQuotaExceeded rejects a song that would take its uploader over the quota.
var ErrQuotaExceeded = errors.New("quota exceeded")

// ErrBlankTitle rejects a change that would leave a song without a title.
var ErrBlankTitle = errors.New("blank title")

// Listing is a stretch of the catalog.
type Listing struct {
	Songs []Song
	Total int  // songs in the catalog, not only in Songs
	More  bool // whether others follow the last of Songs
}
