package store

import (
	"context"
	"fmt"
)

type Playlist struct {
	ID   int64
	Name string
}

// CreatePlaylist adds an empty playlist owned by userID and returns its id.
func (s *Store) CreatePlaylist(ctx context.Context, userID int64, name string) (int64, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO playlists (user_id, name) VALUES (?, ?)`, userID, name)
	if err != nil {
		return 0, fmt.Errorf("create playlist %q: %w", name, err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("create playlist %q: %w", name, err)
	}
	return id, nil
}

// Playlists lists the playlists of userID in creation order.
func (s *Store) Playlists(ctx context.Context, userID int64) ([]Playlist, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name FROM playlists WHERE user_id = ? ORDER BY id`, userID)
	if err != nil {
		return nil, fmt.Errorf("list playlists of user %d: %w", userID, err)
	}
	defer rows.Close()
	var playlists []Playlist
	for rows.Next() {
		var p Playlist
		if err := rows.Scan(&p.ID, &p.Name); err != nil {
			return nil, fmt.Errorf("list playlists of user %d: %w", userID, err)
		}
		playlists = append(playlists, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list playlists of user %d: %w", userID, err)
	}
	return playlists, nil
}
