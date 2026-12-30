package database_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/ncruces/go-sqlite3"

	"github.com/paulosergioamorim/networking-quic-go/internal/database"
)

func open(t *testing.T, path string) *database.DB {
	t.Helper()
	db, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func addUser(c *sqlite3.Conn) error {
	return database.Exec(c, `INSERT INTO users (username, password_hash) VALUES (?, ?)`, "ana", "hash")
}

func countUsers(t *testing.T, db *database.DB) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestWriteSurvivesReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	db := open(t, path)
	if err := db.Write(context.Background(), addUser); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if n := countUsers(t, open(t, path)); n != 1 {
		t.Fatalf("users after reopen: got %d, want 1", n)
	}
}

func TestWriteRollsBackOnError(t *testing.T) {
	db := open(t, filepath.Join(t.TempDir(), "test.db"))
	failure := errors.New("failure")
	err := db.Write(context.Background(), func(c *sqlite3.Conn) error {
		if err := addUser(c); err != nil {
			return err
		}
		return failure
	})
	if !errors.Is(err, failure) {
		t.Fatalf("error: got %v, want %v", err, failure)
	}
	if n := countUsers(t, db); n != 0 {
		t.Fatalf("users after a failed write: got %d, want 0", n)
	}
}

func TestForeignKeysAreEnforced(t *testing.T) {
	db := open(t, filepath.Join(t.TempDir(), "test.db"))
	_, err := db.Exec(`INSERT INTO playlists (user_id, name) VALUES (1, 'orphan')`)
	if !errors.Is(err, sqlite3.CONSTRAINT_FOREIGNKEY) {
		t.Fatalf("playlist of a missing user: got %v, want a foreign key violation", err)
	}
}
