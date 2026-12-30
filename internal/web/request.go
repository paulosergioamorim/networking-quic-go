package web

import (
	"context"
	"net/http"
	"strconv"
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

// PathID parses the {id} path wildcard, a row id.
func PathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil
}
