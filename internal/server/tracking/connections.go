// Package tracking keeps the QUIC connections a server holds.
package tracking

import (
	"context"
	"crypto/rand"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/quic-go/quic-go"
)

type (
	connKey     struct{}
	registryKey struct{}
)

// TrackedConn is a QUIC connection, the id its samples are recorded under and the user last seen on it, zero while
// none has logged in.
type TrackedConn struct {
	ID     string
	Conn   *quic.Conn
	UserID atomic.Int64
}

// Registry holds the QUIC connections of one Serve.
type Registry struct {
	mu    sync.Mutex
	conns []*TrackedConn
}

// Track registers c and keeps it where the handlers of its requests can reach
// it. It is the http3.Server's ConnContext.
func (reg *Registry) Track(ctx context.Context, c *quic.Conn) context.Context {
	t := &TrackedConn{ID: rand.Text(), Conn: c}
	reg.mu.Lock()
	defer reg.mu.Unlock()
	reg.conns = append(reg.conns, t)
	context.AfterFunc(c.Context(), func() { reg.forget(t) })
	return context.WithValue(ctx, connKey{}, t)
}

func (reg *Registry) forget(t *TrackedConn) {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	reg.conns = slices.DeleteFunc(reg.conns, func(c *TrackedConn) bool { return c == t })
}

// Provide makes reg reachable from every request h serves, over TCP too: an
// admin who has fallen back still sees the QUIC connections.
func (reg *Registry) Provide(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), registryKey{}, reg)))
	})
}

func (reg *Registry) List() []*TrackedConn {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	return slices.Clone(reg.conns)
}

// RequestConn returns the QUIC connection r arrived on, or nil over TCP.
func RequestConn(r *http.Request) *TrackedConn {
	t, _ := r.Context().Value(connKey{}).(*TrackedConn)
	return t
}

// ActiveConns returns the connections of the registry serving r.
func ActiveConns(r *http.Request) []*TrackedConn {
	if reg, ok := r.Context().Value(registryKey{}).(*Registry); ok {
		return reg.List()
	}
	return nil
}
