package store

import (
	"context"
	"fmt"
)

// Sort is an order of the catalog.
type Sort string

const (
	ByTitle  Sort = "title"
	ByArtist Sort = "artist"
)

// SongsPage lists up to limit songs of the catalog in the given order, starting
// after the song after, or from the beginning if it is nil. Only the title,
// artist and id of after matter, so it works even if that song is gone.
func (s *Store) SongsPage(ctx context.Context, sort Sort, after *Song, limit int) ([]Song, error) {
	// Each order ends in the id, so that it is total, and matches an index.
	key := "title COLLATE NOCASE, id"
	if sort == ByArtist {
		key = "artist COLLATE NOCASE, title COLLATE NOCASE, id"
	}
	where := ""
	var args []any
	// SQLite seeks the index with a row value only if the collation is on the
	// right of the comparison, not on the columns.
	if after != nil {
		if sort == ByArtist {
			where = "WHERE (artist, title, id) > (? COLLATE NOCASE, ? COLLATE NOCASE, ?)"
			args = append(args, after.Artist, after.Title, after.ID)
		} else {
			where = "WHERE (title, id) > (? COLLATE NOCASE, ?)"
			args = append(args, after.Title, after.ID)
		}
	}
	songs, err := s.querySongs(ctx, `SELECT id, title, artist, duration_ms, mime, COALESCE(uploaded_by, 0) FROM songs `+
		where+` ORDER BY `+key+` LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, fmt.Errorf("page of songs by %s: %w", sort, err)
	}
	return songs, nil
}

// CountSongs is how many songs the catalog holds.
func (s *Store) CountSongs(ctx context.Context) (int, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM songs`).Scan(&n); err != nil {
		return 0, fmt.Errorf("count songs: %w", err)
	}
	return n, nil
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
