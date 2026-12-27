package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"math"
	"time"

	"github.com/ncruces/go-sqlite3"
)

// errDuplicate rolls back an AddSong whose audio the catalog already holds.
var errDuplicate = errors.New("duplicate audio")

type Song struct {
	ID         int64 // set by the store; ignored by AddSong
	Title      string
	Artist     string
	Mime       string
	Duration   time.Duration
	UploadedBy int64 // user id; 0 if imported from the command line
}

// Sort is an order of the catalog.
type Sort string

const (
	ByTitle  Sort = "title"
	ByArtist Sort = "artist"
)

// ParseSort is the order named name, by title unless by artist.
func ParseSort(name string) Sort {
	if Sort(name) == ByArtist {
		return ByArtist
	}
	return ByTitle
}

// ErrQuotaExceeded rejects a song that would take its uploader over the quota.
var ErrQuotaExceeded = errors.New("quota exceeded")

type addConfig struct{ quota int64 }

// AddOption changes how AddSong accepts a song.
type AddOption func(*addConfig)

// WithinQuota rejects, with ErrQuotaExceeded, a song that would take the audio
// uploaded by song.UploadedBy past n bytes.
func WithinQuota(n int64) AddOption {
	return func(c *addConfig) { c.quota = n }
}

// AddSong stores song with the size bytes read from data. The audio is copied
// into the blob incrementally, never held whole in memory. If the catalog
// already holds the same audio, AddSong returns that song's id and added false.
func (s *Store) AddSong(ctx context.Context, song Song, data io.Reader, size int64, opts ...AddOption) (id int64, added bool, err error) {
	cfg := addConfig{quota: math.MaxInt64}
	for _, opt := range opts {
		opt(&cfg)
	}
	var existing int64
	err = s.raw(ctx, func(c *sqlite3.Conn) (err error) {
		tx, err := c.BeginImmediate()
		if err != nil {
			return err
		}
		defer tx.End(&err)

		err = exec(c, `INSERT INTO songs (title, artist, duration_ms, mime, size, uploaded_by) VALUES (?, ?, ?, ?, ?, NULLIF(?, 0))`,
			song.Title, song.Artist, song.Duration.Milliseconds(), song.Mime, size, song.UploadedBy)
		if err != nil {
			return err
		}
		id = c.LastInsertRowID()
		if err := exec(c, `INSERT INTO song_data (song_id, data) VALUES (?, ?)`, id, zeroBlob(size)); err != nil {
			return err
		}

		blob, err := c.OpenBlob("main", "song_data", "data", id, true)
		if err != nil {
			return err
		}
		defer blob.Close()
		// The hash is only known once the audio has streamed into the blob, so
		// a duplicate is detected after the copy and its rows rolled back.
		hash := sha256.New()
		n, err := io.Copy(blob, io.TeeReader(io.LimitReader(data, size), hash))
		if err != nil {
			return err
		}
		if n < size {
			return fmt.Errorf("got %d of %d bytes: %w", n, size, io.ErrUnexpectedEOF)
		}
		sum := hash.Sum(nil)

		found, err := queryRow(c, `SELECT id FROM songs WHERE sha256 = ?`,
			func(row *sqlite3.Stmt) { existing = row.ColumnInt64(0) }, sum)
		if err != nil {
			return err
		}
		if found {
			return errDuplicate
		}
		// Checked after the duplicate, which takes no space, and inside the
		// transaction, so that concurrent uploads cannot both fit in the same room.
		var used int64
		_, err = queryRow(c, `SELECT SUM(size) FROM songs WHERE uploaded_by = ?`,
			func(row *sqlite3.Stmt) { used = row.ColumnInt64(0) }, song.UploadedBy)
		if err != nil {
			return err
		}
		if used > cfg.quota {
			return ErrQuotaExceeded
		}
		return exec(c, `UPDATE songs SET sha256 = ? WHERE id = ?`, sum, id)
	})
	if errors.Is(err, errDuplicate) {
		return existing, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("add song %q: %w", song.Title, err)
	}
	return id, true, nil
}

// WithAudio calls fn with the audio of song id and its SHA-256. The reader is only valid
// during fn: the blob is bound to a connection held for fn's duration.
func (s *Store) WithAudio(ctx context.Context, id int64, fn func(mime string, sum []byte, audio io.ReadSeeker) error) error {
	err := s.raw(ctx, func(c *sqlite3.Conn) error {
		var mime string
		var sum []byte
		found, err := queryRow(c, `SELECT mime, sha256 FROM songs WHERE id = ?`,
			func(row *sqlite3.Stmt) { mime, sum = row.ColumnText(0), row.ColumnBlob(1, nil) }, id)
		if err != nil {
			return err
		}
		if !found {
			return ErrNotFound
		}

		blob, err := c.OpenBlob("main", "song_data", "data", id, false)
		if err != nil {
			return err
		}
		defer blob.Close()
		return fn(mime, sum, blob)
	})
	if err != nil {
		return fmt.Errorf("audio of song %d: %w", id, err)
	}
	return nil
}

// Song returns song id, or ErrNotFound.
func (s *Store) Song(ctx context.Context, id int64) (Song, error) {
	song := Song{ID: id}
	var durationMs int64
	err := s.db.QueryRowContext(ctx, `SELECT title, artist, duration_ms, mime, COALESCE(uploaded_by, 0) FROM songs WHERE id = ?`, id).
		Scan(&song.Title, &song.Artist, &durationMs, &song.Mime, &song.UploadedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return Song{}, fmt.Errorf("song %d: %w", id, ErrNotFound)
	}
	if err != nil {
		return Song{}, fmt.Errorf("song %d: %w", id, err)
	}
	song.Duration = time.Duration(durationMs) * time.Millisecond
	return song, nil
}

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

// querySongs runs a query selecting id, title, artist, duration_ms, mime and
// uploaded_by, the latter as 0 when NULL.
func (s *Store) querySongs(ctx context.Context, query string, args ...any) ([]Song, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var songs []Song
	for rows.Next() {
		var song Song
		var durationMs int64
		if err := rows.Scan(&song.ID, &song.Title, &song.Artist, &durationMs, &song.Mime, &song.UploadedBy); err != nil {
			return nil, err
		}
		song.Duration = time.Duration(durationMs) * time.Millisecond
		songs = append(songs, song)
	}
	return songs, rows.Err()
}

// UpdateSong sets the title and artist of song id, keeping the one given as nil,
// or returns ErrNotFound.
func (s *Store) UpdateSong(ctx context.Context, id int64, title, artist *string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE songs SET title = COALESCE(?, title), artist = COALESCE(?, artist) WHERE id = ?`,
		title, artist, id)
	if err != nil {
		return fmt.Errorf("update song %d: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("update song %d: %w", id, err)
	}
	if n == 0 {
		return fmt.Errorf("update song %d: %w", id, ErrNotFound)
	}
	return nil
}

// DeleteOption restricts which songs DeleteSong removes.
type DeleteOption func(*deleteConfig)

type deleteConfig struct{ uploader *int64 }

// UploadedBy removes the song only if userID uploaded it.
func UploadedBy(userID int64) DeleteOption {
	return func(c *deleteConfig) { c.uploader = &userID }
}

// DeleteSong removes song id from the catalog and from every playlist. It
// returns ErrNotFound if there is no such song that the options allow removing.
func (s *Store) DeleteSong(ctx context.Context, id int64, opts ...DeleteOption) error {
	var cfg deleteConfig
	for _, opt := range opts {
		opt(&cfg)
	}
	err := s.raw(ctx, func(c *sqlite3.Conn) (err error) {
		tx, err := c.BeginImmediate()
		if err != nil {
			return err
		}
		defer tx.End(&err)

		// Checked inside the transaction: SQLite may give the id of a removed
		// song to the next one, which can be someone else's.
		var uploader int64
		found, err := queryRow(c, `SELECT COALESCE(uploaded_by, 0) FROM songs WHERE id = ?`,
			func(row *sqlite3.Stmt) { uploader = row.ColumnInt64(0) }, id)
		if err != nil {
			return err
		}
		if !found || cfg.uploader != nil && uploader != *cfg.uploader {
			return ErrNotFound
		}
		// A cascade would leave holes in the positions, so tracks are removed one
		// at a time. Each removal shifts the rest, hence the fresh lookup.
		for {
			var playlistID int64
			var position int
			found, err := queryRow(c, `SELECT playlist_id, position FROM playlist_songs WHERE song_id = ? LIMIT 1`,
				func(row *sqlite3.Stmt) { playlistID, position = row.ColumnInt64(0), row.ColumnInt(1) }, id)
			if err != nil {
				return err
			}
			if !found {
				break
			}
			if err := removeTrack(c, playlistID, position); err != nil {
				return err
			}
		}
		return exec(c, `DELETE FROM songs WHERE id = ?`, id)
	})
	if err != nil {
		return fmt.Errorf("delete song %d: %w", id, err)
	}
	return nil
}
