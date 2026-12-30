package playlists

import (
	"context"
	"strings"

	"github.com/paulosergioamorim/networking-quic-go/internal/database"
)

// Service holds the playlists. To anyone but its owner, a playlist is not found.
type Service struct{ repository }

func NewService(db *database.DB) *Service {
	return &Service{repository{db}}
}

// Create adds an empty playlist owned by userID and returns its id, or ErrUnnamed.
func (s *Service) Create(ctx context.Context, userID int64, name string) (int64, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return 0, ErrUnnamed
	}
	return s.create(ctx, userID, name)
}

// Rename renames playlist id of userID. It returns ErrUnnamed or apperr.ErrNotFound
// if it cannot.
func (s *Service) Rename(ctx context.Context, userID, id int64, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return ErrUnnamed
	}
	return s.rename(ctx, userID, id, name)
}

// Tracks returns up to limit tracks of playlist id of userID that come after
// position after (-1 for the first ones), or apperr.ErrNotFound.
func (s *Service) Tracks(ctx context.Context, userID, id int64, after, limit int) (Listing, error) {
	songs, total, err := s.Page(ctx, userID, id, after, limit)
	if err != nil {
		return Listing{}, err
	}
	listing := Listing{Total: total, More: len(songs) > 0 && after+1+len(songs) < total}
	for i, song := range songs {
		listing.Tracks = append(listing.Tracks, Track{Song: song, Position: after + 1 + i})
	}
	return listing, nil
}
