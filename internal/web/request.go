package web

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	"github.com/paulosergioamorim/networking-quic-go/internal/apperr"
)

// User is who a request comes from.
type User struct {
	ID    int64
	Admin bool
}

type userKey struct{}

// WithUser records in ctx the user the request comes from.
func WithUser(ctx context.Context, u User) context.Context {
	return context.WithValue(ctx, userKey{}, u)
}

// RequestUser returns the user recorded by WithUser, the zero User if none.
func RequestUser(r *http.Request) User {
	u, _ := r.Context().Value(userKey{}).(User)
	return u
}

// UserID returns the id of RequestUser.
func UserID(r *http.Request) int64 {
	return RequestUser(r).ID
}

// PathID parses the {id} path wildcard, a row id. A malformed one is that of no
// row, hence apperr.ErrNotFound.
func PathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("id %q: %w", r.PathValue("id"), apperr.ErrNotFound)
	}
	return id, nil
}
