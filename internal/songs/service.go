package songs

import (
	"context"
	"strings"

	"github.com/ncruces/go-sqlite3"

	"github.com/paulosergioamorim/networking-quic-go/internal/database"
)

// pageSize is how many songs a Listing holds at most.
const pageSize = 50

// ForgetFunc removes every reference to a song that is about to be deleted. It
// runs in the transaction of the deletion, on its connection.
type ForgetFunc func(c *sqlite3.Conn, songID int64) error

// Service is the catalog.
type Service struct{ repository }

// NewService takes forget from the feature that refers to songs, which this
// package cannot import: that one already imports it.
func NewService(db *database.DB, forget ForgetFunc) *Service {
	return &Service{repository{db, forget}}
}

// List returns the songs that come after the song after, as Page does.
func (s *Service) List(ctx context.Context, sort Sort, after *Song) (Listing, error) {
	// One more than returned, to know whether others follow.
	songs, err := s.Page(ctx, sort, after, pageSize+1)
	if err != nil {
		return Listing{}, err
	}
	total, err := s.Count(ctx)
	if err != nil {
		return Listing{}, err
	}
	return Listing{Songs: songs[:min(len(songs), pageSize)], Total: total, More: len(songs) > pageSize}, nil
}

// Update sets the title and artist of song id, keeping the one given as nil. It
// returns ErrBlankTitle, or apperr.ErrNotFound if there is no such song. Spaces
// around either are dropped.
func (s *Service) Update(ctx context.Context, id int64, title, artist *string) error {
	title, artist = trimmed(title), trimmed(artist)
	if title != nil && *title == "" {
		return ErrBlankTitle
	}
	return s.update(ctx, id, title, artist)
}

func trimmed(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	return &t
}
