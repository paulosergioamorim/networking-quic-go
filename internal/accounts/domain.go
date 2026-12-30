// Package accounts registers users, logs them in and tells who a request is from.
package accounts

import (
	"errors"
	"time"
)

const (
	// NIST SP 800-63B minimum for a password that is the only factor,
	// counted in code points.
	minPasswordLength = 15
	sessionTTL        = 30 * 24 * time.Hour
)

var (
	ErrUsernameTaken    = errors.New("username taken")
	ErrPasswordTooShort = errors.New("password too short")
	// ErrBadCredentials does not tell an unknown user from a wrong password.
	ErrBadCredentials = errors.New("bad credentials")
)

// User is who a session belongs to.
type User struct {
	ID    int64
	Admin bool
}
