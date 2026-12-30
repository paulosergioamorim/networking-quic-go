// Package playlists keeps the private playlists of each user.
package playlists

import (
	"errors"

	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
)

// ErrUnnamed rejects a playlist with a blank name.
var ErrUnnamed = errors.New("playlist without a name")

type Playlist struct {
	ID   int64
	Name string
}

// Track is a song at a position of a playlist, counted from 0.
type Track struct {
	songs.Song
	Position int
}

// Listing is a stretch of a playlist.
type Listing struct {
	Tracks []Track
	Total  int  // tracks in the playlist, not only in Tracks
	More   bool // whether others follow the last of Tracks
}
