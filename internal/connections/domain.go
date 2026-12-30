// Package connections keeps the QUIC connections a server holds, shows users their
// own and records what each one measures.
package connections

import (
	"context"
	"crypto/rand"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/quic-go/quic-go"
)

// TrackedConn is a QUIC connection, the id its samples are recorded under and the
// user last seen on it, zero while none has logged in.
type TrackedConn struct {
	ID     string
	Conn   *quic.Conn
	UserID atomic.Int64
}

// Registry holds the QUIC connections of one server.Serve.
type Registry struct {
	mu    sync.Mutex
	conns []*TrackedConn
}

type connKey struct{}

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

// List returns the connections open now.
func (reg *Registry) List() []*TrackedConn {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	return slices.Clone(reg.conns)
}

// Sample is what a QUIC connection measured up to Time. The counters are
// totals since the connection began.
type Sample struct {
	ConnID                                    string
	UserID                                    int64
	Time                                      time.Time
	MinRTT, LatestRTT, SmoothedRTT, RTTVar    time.Duration
	BytesSent, BytesReceived, BytesLost       uint64
	PacketsSent, PacketsReceived, PacketsLost uint64
}

func (t *TrackedConn) sample(userID int64, now time.Time) Sample {
	stats := t.Conn.ConnectionStats()
	return Sample{
		ConnID:          t.ID,
		UserID:          userID,
		Time:            now,
		MinRTT:          stats.MinRTT,
		LatestRTT:       stats.LatestRTT,
		SmoothedRTT:     stats.SmoothedRTT,
		RTTVar:          stats.MeanDeviation,
		BytesSent:       stats.BytesSent,
		BytesReceived:   stats.BytesReceived,
		BytesLost:       stats.BytesLost,
		PacketsSent:     stats.PacketsSent,
		PacketsReceived: stats.PacketsReceived,
		PacketsLost:     stats.PacketsLost,
	}
}
