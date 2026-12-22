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

// RenamePlaylist renames playlist id of userID, or returns ErrNotFound. Another
// user's playlist is not found either, so its existence does not leak.
func (s *Store) RenamePlaylist(ctx context.Context, userID, id int64, name string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE playlists SET name = ? WHERE id = ? AND user_id = ?`, name, id, userID)
	if err != nil {
		return fmt.Errorf("rename playlist %d: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rename playlist %d: %w", id, err)
	}
	if n == 0 {
		return fmt.Errorf("rename playlist %d: %w", id, ErrNotFound)
	}
	return nil
}
