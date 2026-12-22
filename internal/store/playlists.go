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

// AddToPlaylist appends song songID to playlist playlistID of userID. It returns
// ErrNotFound if the song does not exist or the playlist is not the user's.
func (s *Store) AddToPlaylist(ctx context.Context, userID, playlistID, songID int64) error {
	// One statement, so two concurrent appends cannot take the same position.
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO playlist_songs (playlist_id, position, song_id)
		SELECT p.id, (SELECT COALESCE(MAX(position) + 1, 0) FROM playlist_songs WHERE playlist_id = p.id), s.id
		FROM playlists p, songs s
		WHERE p.id = ? AND p.user_id = ? AND s.id = ?`, playlistID, userID, songID)
	if err != nil {
		return fmt.Errorf("add song %d to playlist %d: %w", songID, playlistID, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("add song %d to playlist %d: %w", songID, playlistID, err)
	}
	if n == 0 {
		return fmt.Errorf("add song %d to playlist %d: %w", songID, playlistID, ErrNotFound)
	}
	return nil
}

// PlaylistSongs lists the songs of playlist playlistID of userID in playing
// order, or returns ErrNotFound.
func (s *Store) PlaylistSongs(ctx context.Context, userID, playlistID int64) ([]Song, error) {
	// An empty playlist and someone else's both yield no rows below.
	var found bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM playlists WHERE id = ? AND user_id = ?)`,
		playlistID, userID).Scan(&found)
	if err != nil {
		return nil, fmt.Errorf("songs of playlist %d: %w", playlistID, err)
	}
	if !found {
		return nil, fmt.Errorf("songs of playlist %d: %w", playlistID, ErrNotFound)
	}
	songs, err := s.querySongs(ctx, `
		SELECT s.id, s.title, s.artist, s.duration_ms, s.mime
		FROM playlist_songs ps JOIN songs s ON s.id = ps.song_id
		WHERE ps.playlist_id = ? ORDER BY ps.position`, playlistID)
	if err != nil {
		return nil, fmt.Errorf("songs of playlist %d: %w", playlistID, err)
	}
	return songs, nil
}

// DeletePlaylist removes playlist id of userID and its tracks, or returns ErrNotFound.
func (s *Store) DeletePlaylist(ctx context.Context, userID, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM playlists WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return fmt.Errorf("delete playlist %d: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete playlist %d: %w", id, err)
	}
	if n == 0 {
		return fmt.Errorf("delete playlist %d: %w", id, ErrNotFound)
	}
	return nil
}
