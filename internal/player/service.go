// Package player plays songs, one after the other.
package player

import (
	"context"

	"github.com/paulosergioamorim/networking-quic-go/internal/apperr"
	"github.com/paulosergioamorim/networking-quic-go/internal/playlists"
	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
)

// Service finds the song to play and the one that follows it.
type Service struct {
	catalog *songs.Service
	mixes   *playlists.Service
}

func NewService(catalog *songs.Service, mixes *playlists.Service) *Service {
	return &Service{catalog, mixes}
}

// CatalogSong returns song id and the next one in the order of sort. The first
// follows the last.
func (s *Service) CatalogSong(ctx context.Context, id int64, sort songs.Sort) (song, next songs.Song, err error) {
	song, err = s.catalog.Get(ctx, id)
	if err != nil {
		return songs.Song{}, songs.Song{}, err
	}
	following, err := s.catalog.Page(ctx, sort, &song, 1)
	if err == nil && len(following) == 0 {
		following, err = s.catalog.Page(ctx, sort, nil, 1)
	}
	if err != nil {
		return songs.Song{}, songs.Song{}, err
	}
	if len(following) == 0 { // the song was deleted meanwhile
		return songs.Song{}, songs.Song{}, apperr.ErrNotFound
	}
	return song, following[0], nil
}

// PlaylistTrack returns the song at position of a playlist of userID, and whether
// it is the last.
func (s *Service) PlaylistTrack(ctx context.Context, userID, playlistID int64, position int) (song songs.Song, last bool, err error) {
	if position < 0 {
		return songs.Song{}, false, apperr.ErrNotFound
	}
	// The track and the one after it.
	tracks, _, err := s.mixes.Page(ctx, userID, playlistID, position-1, 2)
	if err != nil {
		return songs.Song{}, false, err
	}
	if len(tracks) == 0 {
		return songs.Song{}, false, apperr.ErrNotFound
	}
	return tracks[0], len(tracks) == 1, nil
}
