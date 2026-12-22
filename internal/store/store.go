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

		stmt, _, err := c.Prepare(`INSERT INTO songs (title, artist, duration_ms, mime, size) VALUES (?, ?, ?, ?, ?)`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		stmt.BindText(1, song.Title)
		stmt.BindText(2, song.Artist)
		stmt.BindInt64(3, song.Duration.Milliseconds())
		stmt.BindText(4, song.Mime)
		stmt.BindInt64(5, size)
		if err := stmt.Exec(); err != nil {
			return err
		}
		id = c.LastInsertRowID()

		zero, _, err := c.Prepare(`INSERT INTO song_data (song_id, data) VALUES (?, ?)`)
		if err != nil {
			return err
		}
		defer zero.Close()
		zero.BindInt64(1, id)
		zero.BindZeroBlob(2, size)
		if err := zero.Exec(); err != nil {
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

		find, _, err := c.Prepare(`SELECT id FROM songs WHERE sha256 = ?`)
		if err != nil {
			return err
		}
		defer find.Close()
		find.BindBlob(1, sum)
		if find.Step() {
			existing = find.ColumnInt64(0)
			return errDuplicate
		}
		if err := find.Err(); err != nil {
			return err
		}

		set, _, err := c.Prepare(`UPDATE songs SET sha256 = ? WHERE id = ?`)
		if err != nil {
			return err
		}
		defer set.Close()
		set.BindBlob(1, sum)
		set.BindInt64(2, id)
		return set.Exec()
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
		stmt, _, err := c.Prepare(`SELECT mime FROM songs WHERE id = ?`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		stmt.BindInt64(1, id)
		if !stmt.Step() {
			if err := stmt.Err(); err != nil {
				return err
			}
			return ErrNotFound
		}
		mime := stmt.ColumnText(0)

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
