package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"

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
	sha256 BLOB UNIQUE, -- of the audio; NULL only inside AddSong's transaction
	uploaded_by INTEGER REFERENCES users(id) -- NULL if imported from the command line
);
-- One per order of the catalog; the rowid, which ends every index, breaks ties.
CREATE INDEX IF NOT EXISTS songs_by_title ON songs(title COLLATE NOCASE);
CREATE INDEX IF NOT EXISTS songs_by_artist ON songs(artist COLLATE NOCASE, title COLLATE NOCASE);
CREATE TABLE IF NOT EXISTS song_data (
	song_id INTEGER PRIMARY KEY REFERENCES songs(id) ON DELETE CASCADE,
	data    BLOB NOT NULL
);
CREATE TABLE IF NOT EXISTS users (
	id            INTEGER PRIMARY KEY,
	username      TEXT NOT NULL UNIQUE,
	password_hash TEXT NOT NULL,
	is_admin      INTEGER NOT NULL DEFAULT 0 CHECK (is_admin in (0, 1)),
	created_at    INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE TABLE IF NOT EXISTS sessions (
	token      TEXT PRIMARY KEY,
	user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	expires_at INTEGER NOT NULL -- unix seconds
);
CREATE TABLE IF NOT EXISTS playlists (
	id         INTEGER PRIMARY KEY,
	user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	name       TEXT NOT NULL,
	created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE TABLE IF NOT EXISTS playlist_songs (
	playlist_id INTEGER NOT NULL REFERENCES playlists(id) ON DELETE CASCADE,
	position    INTEGER NOT NULL, -- 0-based
	song_id     INTEGER NOT NULL REFERENCES songs(id),
	PRIMARY KEY (playlist_id, position)
);
CREATE TABLE IF NOT EXISTS conn_samples (
	conn_id          TEXT NOT NULL,
	user_id          INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	ts               INTEGER NOT NULL, -- unix seconds
	min_rtt_us       INTEGER NOT NULL,
	latest_rtt_us    INTEGER NOT NULL,
	srtt_us          INTEGER NOT NULL,
	rttvar_us        INTEGER NOT NULL,
	bytes_sent       INTEGER NOT NULL,
	bytes_received   INTEGER NOT NULL,
	bytes_lost       INTEGER NOT NULL,
	packets_sent     INTEGER NOT NULL,
	packets_received INTEGER NOT NULL,
	packets_lost     INTEGER NOT NULL,
	PRIMARY KEY (conn_id, ts)
);
CREATE INDEX IF NOT EXISTS conn_samples_ts ON conn_samples(ts);
`

var (
	ErrNotFound      = errors.New("not found")
	ErrUsernameTaken = errors.New("username taken")
)

type Store struct {
	db *sql.DB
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
