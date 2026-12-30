package store

import (
	"errors"

	"github.com/paulosergioamorim/networking-quic-go/internal/apperr"
	"github.com/paulosergioamorim/networking-quic-go/internal/database"
)

var (
	ErrNotFound      = apperr.ErrNotFound
	ErrUsernameTaken = errors.New("username taken")
)

type Store struct {
	db *database.DB
}

func Open(path string) (*Store, error) {
	db, err := database.Open(path)
	if err != nil {
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}
