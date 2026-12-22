package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/url"
	"time"

	"github.com/ncruces/go-sqlite3"
	"github.com/ncruces/go-sqlite3/driver"
)

// song_data.song_id is an INTEGER PRIMARY KEY, so it aliases the rowid that
// incremental blob I/O addresses rows by.
const schema = `
CREATE TABLE IF NOT EXISTS songs (
	id     INTEGER PRIMARY KEY,
	title  TEXT NOT NULL,
	artist TEXT NOT NULL,
	duration_ms INTEGER NOT NULL,
	mime   TEXT NOT NULL,
	size   INTEGER NOT NULL,
	sha256 BLOB UNIQUE -- of the audio; NULL only inside AddSong's transaction
);
CREATE TABLE IF NOT EXISTS song_data (
	song_id INTEGER PRIMARY KEY REFERENCES songs(id) ON DELETE CASCADE,
	data    BLOB NOT NULL
);
CREATE TABLE IF NOT EXISTS users (
	id            INTEGER PRIMARY KEY,
	username      TEXT NOT NULL UNIQUE,
	password_hash TEXT NOT NULL,
	is_admin      INTEGER NOT NULL DEFAULT 0,
	created_at    INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE TABLE IF NOT EXISTS sessions (
	token      TEXT PRIMARY KEY,
	user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	expires_at INTEGER NOT NULL -- unix seconds
);
`

var ErrNotFound = errors.New("not found")

// errDuplicate rolls back an AddSong whose audio the catalog already holds.
var errDuplicate = errors.New("duplicate audio")

type Store struct {
	db *sql.DB
}

type Song struct {
	ID       int64 // set by the store; ignored by AddSong
	Title    string
	Artist   string
	Mime     string
	Duration time.Duration
}

func Open(path string) (*Store, error) {
	dsn := url.URL{
		Scheme:   "file",
		OmitHost: true,
		Path:     path,
		RawQuery: "_pragma=journal_mode(wal)&_pragma=foreign_keys(on)&_pragma=busy_timeout(5000)",
	}
	db, err := driver.Open(dsn.String())
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("create schema: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

// AddSong stores song with the size bytes read from data. The audio is copied
// into the blob incrementally, never held whole in memory. If the catalog
// already holds the same audio, AddSong returns that song's id and added false.
func (s *Store) AddSong(ctx context.Context, song Song, data io.Reader, size int64) (id int64, added bool, err error) {
	var existing int64
	err = s.raw(ctx, func(c *sqlite3.Conn) (err error) {
		tx, err := c.BeginImmediate()
		if err != nil {
			return err
		}
		defer tx.End(&err)

		err = exec(c, `INSERT INTO songs (title, artist, duration_ms, mime, size) VALUES (?, ?, ?, ?, ?)`,
			song.Title, song.Artist, song.Duration.Milliseconds(), song.Mime, size)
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

// WithAudio calls fn with the audio of song id. The reader is only valid
// during fn: the blob is bound to a connection held for fn's duration.
func (s *Store) WithAudio(ctx context.Context, id int64, fn func(mime string, audio io.ReadSeeker) error) error {
	err := s.raw(ctx, func(c *sqlite3.Conn) error {
		var mime string
		found, err := queryRow(c, `SELECT mime FROM songs WHERE id = ?`,
			func(row *sqlite3.Stmt) { mime = row.ColumnText(0) }, id)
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
		return fn(mime, blob)
	})
	if err != nil {
		return fmt.Errorf("audio of song %d: %w", id, err)
	}
	return nil
}

// raw runs fn on a pooled connection's low-level handle, which blob I/O needs.
// database/sql forbids using the handle after fn returns.
func (s *Store) raw(ctx context.Context, fn func(*sqlite3.Conn) error) error {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	return conn.Raw(func(dc any) error {
		return fn(dc.(driver.Conn).Raw())
	})
}

// Song returns song id, or ErrNotFound.
func (s *Store) Song(ctx context.Context, id int64) (Song, error) {
	song := Song{ID: id}
	var durationMs int64
	err := s.db.QueryRowContext(ctx, `SELECT title, artist, duration_ms, mime FROM songs WHERE id = ?`, id).
		Scan(&song.Title, &song.Artist, &durationMs, &song.Mime)
	if errors.Is(err, sql.ErrNoRows) {
		return Song{}, fmt.Errorf("song %d: %w", id, ErrNotFound)
	}
	if err != nil {
		return Song{}, fmt.Errorf("song %d: %w", id, err)
	}
	song.Duration = time.Duration(durationMs) * time.Millisecond
	return song, nil
}

// Songs lists the catalog in insertion order.
func (s *Store) Songs(ctx context.Context) ([]Song, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, title, artist, duration_ms, mime FROM songs ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list songs: %w", err)
	}
	defer rows.Close()
	var songs []Song
	for rows.Next() {
		var song Song
		var durationMs int64
		if err := rows.Scan(&song.ID, &song.Title, &song.Artist, &durationMs, &song.Mime); err != nil {
			return nil, fmt.Errorf("list songs: %w", err)
		}
		song.Duration = time.Duration(durationMs) * time.Millisecond
		songs = append(songs, song)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list songs: %w", err)
	}
	return songs, nil
}
