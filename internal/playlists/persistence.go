package playlists

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/ncruces/go-sqlite3"

	"github.com/paulosergioamorim/networking-quic-go/internal/apperr"
	"github.com/paulosergioamorim/networking-quic-go/internal/database"
	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
)

// repository holds the playlists, in the tables playlists and playlist_songs. It
// reads songs too, to describe the tracks.
type repository struct{ db *database.DB }

// create adds an empty playlist owned by userID and returns its id.
func (r repository) create(ctx context.Context, userID int64, name string) (int64, error) {
	res, err := r.db.ExecContext(ctx, `INSERT INTO playlists (user_id, name) VALUES (?, ?)`, userID, name)
	if err != nil {
		return 0, fmt.Errorf("create playlist %q: %w", name, err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("create playlist %q: %w", name, err)
	}
	return id, nil
}

// Get returns playlist id of userID, or apperr.ErrNotFound.
func (r repository) Get(ctx context.Context, userID, id int64) (Playlist, error) {
	p := Playlist{ID: id}
	err := r.db.QueryRowContext(ctx, `SELECT name FROM playlists WHERE id = ? AND user_id = ?`, id, userID).
		Scan(&p.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return Playlist{}, fmt.Errorf("playlist %d: %w", id, apperr.ErrNotFound)
	}
	if err != nil {
		return Playlist{}, fmt.Errorf("playlist %d: %w", id, err)
	}
	return p, nil
}

// List returns the playlists of userID in creation order.
func (r repository) List(ctx context.Context, userID int64) ([]Playlist, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, name FROM playlists WHERE user_id = ? ORDER BY id`, userID)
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

// rename renames playlist id of userID, or returns apperr.ErrNotFound. Another
// user's playlist is not found either, so its existence does not leak.
func (r repository) rename(ctx context.Context, userID, id int64, name string) error {
	res, err := r.db.ExecContext(ctx, `UPDATE playlists SET name = ? WHERE id = ? AND user_id = ?`, name, id, userID)
	if err != nil {
		return fmt.Errorf("rename playlist %d: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rename playlist %d: %w", id, err)
	}
	if n == 0 {
		return fmt.Errorf("rename playlist %d: %w", id, apperr.ErrNotFound)
	}
	return nil
}

// AddSong appends song songID to playlist playlistID of userID. It returns
// apperr.ErrNotFound if the song does not exist or the playlist is not the user's.
func (r repository) AddSong(ctx context.Context, userID, playlistID, songID int64) error {
	// One statement, so two concurrent appends cannot take the same position.
	res, err := r.db.ExecContext(ctx, `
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
		return fmt.Errorf("add song %d to playlist %d: %w", songID, playlistID, apperr.ErrNotFound)
	}
	return nil
}

// Page lists up to limit tracks of playlist playlistID of userID that
// come after position after (-1 for the first ones), and how many tracks it has.
// It returns apperr.ErrNotFound if the playlist is not the user's.
func (r repository) Page(ctx context.Context, userID, playlistID int64, after, limit int) ([]songs.Song, int, error) {
	// An empty playlist and someone else's both yield no rows below. MAX reads
	// the end of the primary key: positions are contiguous.
	var found bool
	var total int
	err := r.db.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM playlists WHERE id = ?1 AND user_id = ?2),
			(SELECT COALESCE(MAX(position) + 1, 0) FROM playlist_songs WHERE playlist_id = ?1)`,
		playlistID, userID).Scan(&found, &total)
	if err != nil {
		return nil, 0, fmt.Errorf("page of playlist %d: %w", playlistID, err)
	}
	if !found {
		return nil, 0, fmt.Errorf("page of playlist %d: %w", playlistID, apperr.ErrNotFound)
	}
	tracks, err := songs.Query(ctx, r.db, `
		SELECT s.id, s.title, s.artist, s.duration_ms, s.mime, COALESCE(s.uploaded_by, 0)
		FROM playlist_songs ps JOIN songs s ON s.id = ps.song_id
		WHERE ps.playlist_id = ? AND ps.position > ? ORDER BY ps.position LIMIT ?`, playlistID, after, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("page of playlist %d: %w", playlistID, err)
	}
	return tracks, total, nil
}

// Delete removes playlist id of userID and its tracks, or returns apperr.ErrNotFound.
func (r repository) Delete(ctx context.Context, userID, id int64) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM playlists WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return fmt.Errorf("delete playlist %d: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete playlist %d: %w", id, err)
	}
	if n == 0 {
		return fmt.Errorf("delete playlist %d: %w", id, apperr.ErrNotFound)
	}
	return nil
}

// RemoveTrack removes the track at position from playlist playlistID of
// userID, keeping positions contiguous. It returns apperr.ErrNotFound if there is no
// such track or the playlist is not the user's.
func (r repository) RemoveTrack(ctx context.Context, userID, playlistID int64, position int) error {
	err := r.db.Write(ctx, func(c *sqlite3.Conn) error {
		if err := requireTrack(c, userID, playlistID, position); err != nil {
			return err
		}
		return deleteTrack(c, playlistID, position)
	})
	if err != nil {
		return fmt.Errorf("remove track %d of playlist %d: %w", position, playlistID, err)
	}
	return nil
}

// MoveTrack moves the track at position from to position to in playlist
// playlistID of userID, shifting the ones in between. It returns apperr.ErrNotFound if
// either position has no track or the playlist is not the user's.
func (r repository) MoveTrack(ctx context.Context, userID, playlistID int64, from, to int) error {
	err := r.db.Write(ctx, func(c *sqlite3.Conn) error {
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
		return database.Exec(c, `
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

// ForgetSong removes song songID from every playlist. It is a songs.ForgetFunc.
func ForgetSong(c *sqlite3.Conn, songID int64) error {
	// A cascade would leave holes in the positions, so tracks are removed one
	// at a time. Each removal shifts the rest, hence the fresh lookup.
	for {
		var playlistID int64
		var position int
		found, err := database.QueryRow(c, `SELECT playlist_id, position FROM playlist_songs WHERE song_id = ? LIMIT 1`,
			func(row *sqlite3.Stmt) { playlistID, position = row.ColumnInt64(0), row.ColumnInt(1) }, songID)
		if err != nil {
			return err
		}
		if !found {
			return nil
		}
		if err := deleteTrack(c, playlistID, position); err != nil {
			return err
		}
	}
}

// deleteTrack deletes the track at position, which must exist, and closes the gap.
// It must run inside a transaction.
func deleteTrack(c *sqlite3.Conn, playlistID int64, position int) error {
	// Songs move back and the last row goes, so no position is rewritten and
	// the primary key cannot collide halfway through.
	err := database.Exec(c, `
		UPDATE playlist_songs AS ps SET song_id = next.song_id
		FROM playlist_songs AS next
		WHERE ps.playlist_id = ? AND ps.position >= ?
			AND next.playlist_id = ps.playlist_id AND next.position = ps.position + 1`,
		playlistID, position)
	if err != nil {
		return err
	}
	return database.Exec(c, `
		DELETE FROM playlist_songs WHERE playlist_id = ?1
			AND position = (SELECT MAX(position) FROM playlist_songs WHERE playlist_id = ?1)`,
		playlistID)
}

// requireTrack returns apperr.ErrNotFound unless userID owns playlist playlistID and it
// has a track at position.
func requireTrack(c *sqlite3.Conn, userID, playlistID int64, position int) error {
	found, err := database.QueryRow(c, `
		SELECT 1 FROM playlist_songs ps JOIN playlists p ON p.id = ps.playlist_id
		WHERE p.id = ? AND p.user_id = ? AND ps.position = ?`,
		func(*sqlite3.Stmt) {}, playlistID, userID, position)
	if err != nil {
		return err
	}
	if !found {
		return apperr.ErrNotFound
	}
	return nil
}
