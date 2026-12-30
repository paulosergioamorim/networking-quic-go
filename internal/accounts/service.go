package accounts

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"time"
	"unicode/utf8"

	"github.com/paulosergioamorim/networking-quic-go/internal/apperr"
	"github.com/paulosergioamorim/networking-quic-go/internal/auth"
	"github.com/paulosergioamorim/networking-quic-go/internal/database"
)

// Each argon2 computation holds its memory parameter (19 MiB by default), so this
// caps hashing at about 190 MiB however many logins arrive.
const maxConcurrentHashes = 10

// Service holds the users and their sessions.
type Service struct {
	repository
	hasher *auth.Hasher
}

// NewService hashes new and outdated passwords under params.
func NewService(db *database.DB, params auth.Params) *Service {
	return &Service{repository{db}, auth.NewHasher(params, auth.NewSemaphore(maxConcurrentHashes))}
}

// Register adds a user and logs them in, returning the token of the session. It
// returns ErrPasswordTooShort or ErrUsernameTaken if it cannot.
func (s *Service) Register(ctx context.Context, username, password string) (token string, err error) {
	if utf8.RuneCountInString(password) < minPasswordLength {
		return "", ErrPasswordTooShort
	}
	hash, err := s.hasher.Hash(ctx, password)
	if err != nil {
		return "", err
	}
	id, err := s.CreateUser(ctx, username, hash)
	if err != nil {
		return "", err
	}
	return s.CreateSession(ctx, id, sessionTTL)
}

// Login opens a session and returns its token, or ErrBadCredentials.
func (s *Service) Login(ctx context.Context, username, password string) (token string, err error) {
	id, hash, err := s.PasswordHash(ctx, username)
	if errors.Is(err, apperr.ErrNotFound) {
		if err := s.hasher.VerifyMissing(ctx, password); err != nil {
			return "", err
		}
		return "", ErrBadCredentials
	}
	if err != nil {
		return "", err
	}
	ok, err := s.hasher.Verify(ctx, password, hash)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", ErrBadCredentials
	}
	s.rehash(ctx, id, password, hash)
	return s.CreateSession(ctx, id, sessionTTL)
}

// rehash upgrades a hash weaker than the current parameters, while the password
// is at hand. A failure only logs: the credentials were right, and the next
// login tries again.
func (s *Service) rehash(ctx context.Context, userID int64, password, old string) {
	stale, err := s.hasher.NeedsRehash(old)
	if err == nil && !stale {
		return
	}
	var hash string
	if err == nil {
		hash, err = s.hasher.Hash(ctx, password)
	}
	if err == nil {
		err = s.SetPasswordHash(ctx, userID, hash)
	}
	if err != nil {
		slog.Error("rehash password", "user", userID, "err", err)
	}
}

// CreateSession opens a session for userID lasting ttl and returns its token.
func (s *Service) CreateSession(ctx context.Context, userID int64, ttl time.Duration) (token string, err error) {
	// 256 random bits: unguessable, so the token alone authenticates.
	token = rand.Text() + rand.Text()
	return token, s.addSession(ctx, token, userID, time.Now().Add(ttl))
}
