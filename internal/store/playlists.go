package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/ncruces/go-sqlite3"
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

// Playlist returns playlist id of userID, or ErrNotFound.
func (s *Store) Playlist(ctx context.Context, userID, id int64) (Playlist, error) {
	p := Playlist{ID: id}
	err := s.db.QueryRowContext(ctx, `SELECT name FROM playlists WHERE id = ? AND user_id = ?`, id, userID).
		Scan(&p.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return Playlist{}, fmt.Errorf("playlist %d: %w", id, ErrNotFound)
	}
	if err != nil {
		return Playlist{}, fmt.Errorf("playlist %d: %w", id, err)
	}
	return p, nil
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

// PlaylistPage lists up to limit tracks of playlist playlistID of userID that
// come after position after (-1 for the first ones), and how many tracks it has.
// It returns ErrNotFound if the playlist is not the user's.
func (s *Store) PlaylistPage(ctx context.Context, userID, playlistID int64, after, limit int) ([]Song, int, error) {
	// An empty playlist and someone else's both yield no rows below. MAX reads
	// the end of the primary key: positions are contiguous.
	var found bool
	var total int
	err := s.db.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM playlists WHERE id = ?1 AND user_id = ?2),
			(SELECT COALESCE(MAX(position) + 1, 0) FROM playlist_songs WHERE playlist_id = ?1)`,
		playlistID, userID).Scan(&found, &total)
	if err != nil {
		return nil, 0, fmt.Errorf("page of playlist %d: %w", playlistID, err)
	}
	if !found {
		return nil, 0, fmt.Errorf("page of playlist %d: %w", playlistID, ErrNotFound)
	}
	songs, err := s.querySongs(ctx, `
		SELECT s.id, s.title, s.artist, s.duration_ms, s.mime, COALESCE(s.uploaded_by, 0)
		FROM playlist_songs ps JOIN songs s ON s.id = ps.song_id
		WHERE ps.playlist_id = ? AND ps.position > ? ORDER BY ps.position LIMIT ?`, playlistID, after, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("page of playlist %d: %w", playlistID, err)
	}
	return songs, total, nil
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

// RemoveFromPlaylist removes the track at position from playlist playlistID of
// userID, keeping positions contiguous. It returns ErrNotFound if there is no
// such track or the playlist is not the user's.
func (s *Store) RemoveFromPlaylist(ctx context.Context, userID, playlistID int64, position int) error {
	err := s.raw(ctx, func(c *sqlite3.Conn) (err error) {
		tx, err := c.BeginImmediate()
		if err != nil {
			return err
		}
		defer tx.End(&err)

		if err := requireTrack(c, userID, playlistID, position); err != nil {
			return err
		}
		return removeTrack(c, playlistID, position)
	})
	if err != nil {
		return fmt.Errorf("remove track %d of playlist %d: %w", position, playlistID, err)
	}
	return nil
}

// MoveInPlaylist moves the track at position from to position to in playlist
// playlistID of userID, shifting the ones in between. It returns ErrNotFound if
// either position has no track or the playlist is not the user's.
func (s *Store) MoveInPlaylist(ctx context.Context, userID, playlistID int64, from, to int) error {
	err := s.raw(ctx, func(c *sqlite3.Conn) (err error) {
		tx, err := c.BeginImmediate()
		if err != nil {
			return err
		}
		defer tx.End(&err)

		for _, position := range []int{from, to} {
			if err := requireTrack(c, userID, playlistID, position); err != nil {
				return err
			}
		}
		// Rows keep their position and the songs rotate: each row between the
		// two ends takes the song of its neighbour on the far side from to.
		step := 1
		if to < from {
			step = -1
		}
		return exec(c, `
			UPDATE playlist_songs AS ps SET song_id = src.song_id
			FROM playlist_songs AS src
			WHERE ps.playlist_id = ?1 AND ps.position BETWEEN min(?2, ?3) AND max(?2, ?3)
				AND src.playlist_id = ps.playlist_id
				AND src.position = CASE ps.position WHEN ?3 THEN ?2 ELSE ps.position + ?4 END`,
			playlistID, from, to, step)
	})
	if err != nil {
		return fmt.Errorf("move track %d to %d in playlist %d: %w", from, to, playlistID, err)
	}
	return nil
}

// removeTrack deletes the track at position, which must exist, and closes the gap.
// It must run inside a transaction.
func removeTrack(c *sqlite3.Conn, playlistID int64, position int) error {
	// Songs move back and the last row goes, so no position is rewritten and
	// the primary key cannot collide halfway through.
	err := exec(c, `
		UPDATE playlist_songs AS ps SET song_id = next.song_id
		FROM playlist_songs AS next
		WHERE ps.playlist_id = ? AND ps.position >= ?
			AND next.playlist_id = ps.playlist_id AND next.position = ps.position + 1`,
		playlistID, position)
	if err != nil {
		return err
	}
	return exec(c, `
		DELETE FROM playlist_songs WHERE playlist_id = ?1
			AND position = (SELECT MAX(position) FROM playlist_songs WHERE playlist_id = ?1)`,
		playlistID)
}

// requireTrack returns ErrNotFound unless userID owns playlist playlistID and it
// has a track at position.
func requireTrack(c *sqlite3.Conn, userID, playlistID int64, position int) error {
	found, err := queryRow(c, `
		SELECT 1 FROM playlist_songs ps JOIN playlists p ON p.id = ps.playlist_id
		WHERE p.id = ? AND p.user_id = ? AND ps.position = ?`,
		func(*sqlite3.Stmt) {}, playlistID, userID, position)
	if err != nil {
		return err
	}
	if !found {
		return ErrNotFound
	}
	return nil
}
