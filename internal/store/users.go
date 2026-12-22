package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/ncruces/go-sqlite3"
)

// CreateUser adds a user with an already hashed password and returns its id,
// or ErrUsernameTaken.
func (s *Store) CreateUser(ctx context.Context, username, passwordHash string) (int64, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO users (username, password_hash) VALUES (?, ?)`,
		username, passwordHash)
	if errors.Is(err, sqlite3.CONSTRAINT_UNIQUE) {
		return 0, fmt.Errorf("create user %q: %w", username, ErrUsernameTaken)
	}
	if err != nil {
		return 0, fmt.Errorf("create user %q: %w", username, err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("create user %q: %w", username, err)
	}
	return id, nil
}

// PasswordHash returns the id and password hash of username, or ErrNotFound.
func (s *Store) PasswordHash(ctx context.Context, username string) (id int64, hash string, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT id, password_hash FROM users WHERE username = ?`, username).
		Scan(&id, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", fmt.Errorf("user %q: %w", username, ErrNotFound)
	}
	if err != nil {
		return 0, "", fmt.Errorf("user %q: %w", username, err)
	}
	return id, hash, nil
}

// CreateSession opens a session for userID lasting ttl and returns its token.
func (s *Store) CreateSession(ctx context.Context, userID int64, ttl time.Duration) (string, error) {
	// 256 random bits: unguessable, so the token alone authenticates.
	token := rand.Text() + rand.Text()
	_, err := s.db.ExecContext(ctx, `INSERT INTO sessions (token, user_id, expires_at) VALUES (?, ?, ?)`,
		token, userID, time.Now().Add(ttl).Unix())
	if err != nil {
		return "", fmt.Errorf("create session for user %d: %w", userID, err)
	}
	return token, nil
}

// SessionUser returns the id of the user whose unexpired session token is, or ErrNotFound.
func (s *Store) SessionUser(ctx context.Context, token string) (int64, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `SELECT user_id FROM sessions WHERE token = ? AND expires_at > ?`,
		token, time.Now().Unix()).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("session: %w", ErrNotFound)
	}
	if err != nil {
		return 0, fmt.Errorf("session: %w", err)
	}
	return id, nil
}

// DeleteSession ends the session token belongs to, if any.
func (s *Store) DeleteSession(ctx context.Context, token string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token = ?`, token); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// Username returns the name of the user with userID.
func (s *Store) Username(ctx context.Context, userID int64) (string, error) {
	var name string
	if err := s.db.QueryRowContext(ctx, `SELECT username FROM users WHERE id = ?`, userID).Scan(&name); err != nil {
		return "", fmt.Errorf("username of %d: %w", userID, err)
	}
	return name, nil
}

// SetAdmin grants or revokes the admin role of username, or returns ErrNotFound.
func (s *Store) SetAdmin(ctx context.Context, username string, admin bool) error {
	res, err := s.db.ExecContext(ctx, `UPDATE users SET is_admin = ? WHERE username = ?`, admin, username)
	if err != nil {
		return fmt.Errorf("set admin %q: %w", username, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("set admin %q: %w", username, err)
	}
	if n == 0 {
		return fmt.Errorf("set admin %q: %w", username, ErrNotFound)
	}
	return nil
}

// IsAdmin reports whether the user with userID has the admin role.
func (s *Store) IsAdmin(ctx context.Context, userID int64) (bool, error) {
	var admin bool
	if err := s.db.QueryRowContext(ctx, `SELECT is_admin FROM users WHERE id = ?`, userID).Scan(&admin); err != nil {
		return false, fmt.Errorf("is admin %d: %w", userID, err)
	}
	return admin, nil
}

// SetPasswordHash replaces the stored password hash of the user with userID.
func (s *Store) SetPasswordHash(ctx context.Context, userID int64, hash string) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, hash, userID); err != nil {
		return fmt.Errorf("set password hash of user %d: %w", userID, err)
	}
	return nil
}
