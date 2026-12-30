package songs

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

	"github.com/paulosergioamorim/networking-quic-go/internal/apperr"
	"github.com/paulosergioamorim/networking-quic-go/internal/database"
)

// repository holds the songs, in the tables songs and song_data.
type repository struct {
	db     *database.DB
	forget ForgetFunc
}

// errDuplicate rolls back an Add whose audio the catalog already holds.
var errDuplicate = errors.New("duplicate audio")

type addConfig struct{ quota int64 }

// AddOption changes how Add accepts a song.
type AddOption func(*addConfig)

// WithinQuota rejects, with ErrQuotaExceeded, a song that would take the audio
// uploaded by song.UploadedBy past n bytes.
func WithinQuota(n int64) AddOption {
	return func(c *addConfig) { c.quota = n }
}

// Add stores song with the size bytes read from data. The audio is copied
// into the blob incrementally, never held whole in memory. If the catalog
// already holds the same audio, Add returns that song's id and added false.
func (r repository) Add(ctx context.Context, song Song, data io.Reader, size int64, opts ...AddOption) (id int64, added bool, err error) {
	cfg := addConfig{quota: math.MaxInt64}
	for _, opt := range opts {
		opt(&cfg)
	}
	var existing int64
	err = r.db.Write(ctx, func(c *sqlite3.Conn) error {
		err := database.Exec(c, `INSERT INTO songs (title, artist, duration_ms, mime, size, uploaded_by) VALUES (?, ?, ?, ?, ?, NULLIF(?, 0))`,
			song.Title, song.Artist, song.Duration.Milliseconds(), song.Mime, size, song.UploadedBy)
		if err != nil {
			return err
		}
		id = c.LastInsertRowID()
		if err := database.Exec(c, `INSERT INTO song_data (song_id, data) VALUES (?, ?)`, id, database.ZeroBlob(size)); err != nil {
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

		found, err := database.QueryRow(c, `SELECT id FROM songs WHERE sha256 = ?`,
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
		_, err = database.QueryRow(c, `SELECT SUM(size) FROM songs WHERE uploaded_by = ?`,
			func(row *sqlite3.Stmt) { used = row.ColumnInt64(0) }, song.UploadedBy)
		if err != nil {
			return err
		}
		if used > cfg.quota {
			return ErrQuotaExceeded
		}
		return database.Exec(c, `UPDATE songs SET sha256 = ? WHERE id = ?`, sum, id)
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
func (r repository) WithAudio(ctx context.Context, id int64, fn func(mime string, sum []byte, audio io.ReadSeeker) error) error {
	err := r.db.Raw(ctx, func(c *sqlite3.Conn) error {
		var mime string
		var sum []byte
		found, err := database.QueryRow(c, `SELECT mime, sha256 FROM songs WHERE id = ?`,
			func(row *sqlite3.Stmt) { mime, sum = row.ColumnText(0), row.ColumnBlob(1, nil) }, id)
		if err != nil {
			return err
		}
		if !found {
			return apperr.ErrNotFound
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

// Get returns song id, or apperr.ErrNotFound.
func (r repository) Get(ctx context.Context, id int64) (Song, error) {
	song := Song{ID: id}
	var durationMs int64
	err := r.db.QueryRowContext(ctx, `SELECT title, artist, duration_ms, mime, COALESCE(uploaded_by, 0) FROM songs WHERE id = ?`, id).
		Scan(&song.Title, &song.Artist, &durationMs, &song.Mime, &song.UploadedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return Song{}, fmt.Errorf("song %d: %w", id, apperr.ErrNotFound)
	}
	if err != nil {
		return Song{}, fmt.Errorf("song %d: %w", id, err)
	}
	song.Duration = time.Duration(durationMs) * time.Millisecond
	return song, nil
}

// Page lists up to limit songs of the catalog in the given order, starting
// after the song after, or from the beginning if it is nil. Only the title,
// artist and id of after matter, so it works even if that song is gone.
func (r repository) Page(ctx context.Context, sort Sort, after *Song, limit int) ([]Song, error) {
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
	songs, err := Query(ctx, r.db, `SELECT id, title, artist, duration_ms, mime, COALESCE(uploaded_by, 0) FROM songs `+
		where+` ORDER BY `+key+` LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, fmt.Errorf("page of songs by %s: %w", sort, err)
	}
	return songs, nil
}

// Count is how many songs the catalog holds.
func (r repository) Count(ctx context.Context) (int, error) {
	var n int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM songs`).Scan(&n); err != nil {
		return 0, fmt.Errorf("count songs: %w", err)
	}
	return n, nil
}

// update sets the title and artist of song id, keeping the one given as nil,
// or returns apperr.ErrNotFound.
func (r repository) update(ctx context.Context, id int64, title, artist *string) error {
	res, err := r.db.ExecContext(ctx, `UPDATE songs SET title = COALESCE(?, title), artist = COALESCE(?, artist) WHERE id = ?`,
		title, artist, id)
	if err != nil {
		return fmt.Errorf("update song %d: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("update song %d: %w", id, err)
	}
	if n == 0 {
		return fmt.Errorf("update song %d: %w", id, apperr.ErrNotFound)
	}
	return nil
}

// DeleteOption restricts which songs Delete removes.
type DeleteOption func(*deleteConfig)

type deleteConfig struct{ uploader *int64 }

// UploadedBy removes the song only if userID uploaded it.
func UploadedBy(userID int64) DeleteOption {
	return func(c *deleteConfig) { c.uploader = &userID }
}

// Delete removes song id from the catalog and from every playlist. It
// returns apperr.ErrNotFound if there is no such song that the options allow removing.
func (r repository) Delete(ctx context.Context, id int64, opts ...DeleteOption) error {
	var cfg deleteConfig
	for _, opt := range opts {
		opt(&cfg)
	}
	err := r.db.Write(ctx, func(c *sqlite3.Conn) error {
		// Checked inside the transaction: SQLite may give the id of a removed
		// song to the next one, which can be someone else's.
		var uploader int64
		found, err := database.QueryRow(c, `SELECT COALESCE(uploaded_by, 0) FROM songs WHERE id = ?`,
			func(row *sqlite3.Stmt) { uploader = row.ColumnInt64(0) }, id)
		if err != nil {
			return err
		}
		if !found || cfg.uploader != nil && uploader != *cfg.uploader {
			return apperr.ErrNotFound
		}
		if err := r.forget(c, id); err != nil {
			return err
		}
		return database.Exec(c, `DELETE FROM songs WHERE id = ?`, id)
	})
	if err != nil {
		return fmt.Errorf("delete song %d: %w", id, err)
	}
	return nil
}

// Query runs on db a query selecting id, title, artist, duration_ms, mime and
// uploaded_by, the latter as 0 when NULL. It serves the features that list songs in their own order.
func Query(ctx context.Context, db *database.DB, query string, args ...any) ([]Song, error) {
	rows, err := db.QueryContext(ctx, query, args...)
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
