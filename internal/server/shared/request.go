package shared

import (
	"context"
	"net/http"
	"strconv"
)

type userIDKey struct{}

// WithUserID records in ctx the user the request comes from.
func WithUserID(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, userIDKey{}, id)
}

// UserID returns the user recorded by WithUserID, zero if none.
func UserID(r *http.Request) int64 {
	id, _ := r.Context().Value(userIDKey{}).(int64)
	return id
}

// PathID parses the {id} path wildcard, a row id.
func PathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil
}
