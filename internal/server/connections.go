package server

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

// trackedConn is a QUIC connection, the id its samples are recorded under and the user last seen on it, zero while
// none has logged in.
type trackedConn struct {
	id     string
	conn   *quic.Conn
	userID atomic.Int64
}

// connRegistry holds the QUIC connections of one Serve.
type connRegistry struct {
	mu    sync.Mutex
	conns []*trackedConn
}

// track registers c and keeps it where the handlers of its requests can reach
// it. It is the http3.Server's ConnContext.
func (reg *connRegistry) track(ctx context.Context, c *quic.Conn) context.Context {
	t := &trackedConn{id: rand.Text(), conn: c}
	reg.mu.Lock()
	defer reg.mu.Unlock()
	reg.conns = append(reg.conns, t)
	context.AfterFunc(c.Context(), func() { reg.forget(t) })
	return context.WithValue(ctx, connKey{}, t)
}

func (reg *connRegistry) forget(t *trackedConn) {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	reg.conns = slices.DeleteFunc(reg.conns, func(c *trackedConn) bool { return c == t })
}

// provide makes reg reachable from every request h serves, over TCP too: an
// admin who has fallen back still sees the QUIC connections.
func (reg *connRegistry) provide(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), registryKey{}, reg)))
	})
}

func (reg *connRegistry) list() []*trackedConn {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	return slices.Clone(reg.conns)
}

// requestConn returns the QUIC connection r arrived on, or nil over TCP.
func requestConn(r *http.Request) *trackedConn {
	t, _ := r.Context().Value(connKey{}).(*trackedConn)
	return t
}

// activeConns returns the connections of the registry serving r.
func activeConns(r *http.Request) []*trackedConn {
	if reg, ok := r.Context().Value(registryKey{}).(*connRegistry); ok {
		return reg.list()
	}
	return nil
}
