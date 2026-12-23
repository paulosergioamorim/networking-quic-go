package server

import (
	"context"
	"log/slog"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

type serveConfig struct {
	samples  *store.Store
	interval time.Duration
}

// ServeOption changes a default of Serve.
type ServeOption func(*serveConfig)

// WithSampling records in st, every interval, what each QUIC connection with a
// logged in user measures. An interval of zero or less leaves sampling off.
func WithSampling(st *store.Store, interval time.Duration) ServeOption {
	return func(c *serveConfig) { c.samples, c.interval = st, interval }
}

// sample records the connections of conns every interval until ctx is done.
func sample(ctx context.Context, conns *connRegistry, st *store.Store, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			for _, t := range conns.list() {
				userID := t.userID.Load()
				if userID == 0 {
					continue
				}
				stats := t.conn.ConnectionStats()
				err := st.AddConnSample(ctx, store.ConnSample{
					ConnID:          t.id,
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
				})
				// A missed sample is not worth stopping the server for.
				if err != nil && ctx.Err() == nil {
					slog.Error("sample connection", "conn", t.id, "err", err)
				}
			}
		}
	}
}
