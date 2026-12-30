package accounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/ncruces/go-sqlite3"

	"github.com/paulosergioamorim/networking-quic-go/internal/apperr"
	"github.com/paulosergioamorim/networking-quic-go/internal/database"
)

// repository holds the users and their sessions, in the tables of those names.
type repository struct{ db *database.DB }

// CreateUser adds a user with an already hashed password and returns its id,
// or ErrUsernameTaken.
func (r repository) CreateUser(ctx context.Context, username, passwordHash string) (int64, error) {
	res, err := r.db.ExecContext(ctx, `INSERT INTO users (username, password_hash) VALUES (?, ?)`,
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

// PasswordHash returns the id and password hash of username, or apperr.ErrNotFound.
func (r repository) PasswordHash(ctx context.Context, username string) (id int64, hash string, err error) {
	err = r.db.QueryRowContext(ctx, `SELECT id, password_hash FROM users WHERE username = ?`, username).
		Scan(&id, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", fmt.Errorf("user %q: %w", username, apperr.ErrNotFound)
	}
	if err != nil {
		return 0, "", fmt.Errorf("user %q: %w", username, err)
	}
	return id, hash, nil
}

func (r repository) addSession(ctx context.Context, token string, userID int64, expires time.Time) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO sessions (token, user_id, expires_at) VALUES (?, ?, ?)`,
		token, userID, expires.Unix())
	if err != nil {
		return fmt.Errorf("create session for user %d: %w", userID, err)
	}
	return nil
}

// SessionUser returns the user whose unexpired session token is, or apperr.ErrNotFound.
func (r repository) SessionUser(ctx context.Context, token string) (User, error) {
	var user User
	err := r.db.QueryRowContext(ctx, `
		SELECT u.id, u.is_admin FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token = ? AND s.expires_at > ?`, token, time.Now().Unix()).Scan(&user.ID, &user.Admin)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, fmt.Errorf("session: %w", apperr.ErrNotFound)
	}
	if err != nil {
		return User{}, fmt.Errorf("session: %w", err)
	}
	return user, nil
}

// DeleteSession ends the session token belongs to, if any.
func (r repository) DeleteSession(ctx context.Context, token string) error {
	if _, err := r.db.ExecContext(ctx, `DELETE FROM sessions WHERE token = ?`, token); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// Username returns the name of the user with userID.
func (r repository) Username(ctx context.Context, userID int64) (string, error) {
	var name string
	if err := r.db.QueryRowContext(ctx, `SELECT username FROM users WHERE id = ?`, userID).Scan(&name); err != nil {
		return "", fmt.Errorf("username of %d: %w", userID, err)
	}
	return name, nil
}

// SetAdmin grants or revokes the admin role of username, or returns apperr.ErrNotFound.
func (r repository) SetAdmin(ctx context.Context, username string, admin bool) error {
	res, err := r.db.ExecContext(ctx, `UPDATE users SET is_admin = ? WHERE username = ?`, admin, username)
	if err != nil {
		return fmt.Errorf("set admin %q: %w", username, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("set admin %q: %w", username, err)
	}
	if n == 0 {
		return fmt.Errorf("set admin %q: %w", username, apperr.ErrNotFound)
	}
	return nil
}

// SetPasswordHash replaces the stored password hash of the user with userID.
func (r repository) SetPasswordHash(ctx context.Context, userID int64, hash string) error {
	if _, err := r.db.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, hash, userID); err != nil {
		return fmt.Errorf("set password hash of user %d: %w", userID, err)
	}
	return nil
}
