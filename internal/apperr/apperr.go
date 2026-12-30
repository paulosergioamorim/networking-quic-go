// Package apperr holds the errors that every feature reports alike.
package apperr

import "errors"

// ErrNotFound is what something missing yields, and also what belongs to someone
// else, so that its existence does not leak.
var ErrNotFound = errors.New("not found")
