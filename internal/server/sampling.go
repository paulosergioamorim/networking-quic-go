package server

import (
	"context"
	"log/slog"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/server/tracking"
	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

type serveConfig struct {
	samples   *store.Store
	interval  time.Duration
	retention time.Duration
}

// ServeOption changes a default of Serve.
type ServeOption func(*serveConfig)

// WithSampling records in st, every interval, what each QUIC connection with a
// logged in user measures, and discards samples older than retention. An interval
// of zero or less leaves sampling off; a retention of zero or less keeps all.
func WithSampling(st *store.Store, interval, retention time.Duration) ServeOption {
	return func(c *serveConfig) { c.samples, c.interval, c.retention = st, interval, retention }
}

// sample records the connections of conns every cfg.interval until ctx is done.
func sample(ctx context.Context, conns *tracking.Registry, cfg serveConfig) {
	st := cfg.samples
	ticker := time.NewTicker(cfg.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if cfg.retention > 0 {
				err := st.DeleteConnSamplesBefore(ctx, now.Add(-cfg.retention))
				if err != nil && ctx.Err() == nil {
					slog.Error("discard old samples", "err", err)
				}
			}
			for _, t := range conns.List() {
				userID := t.UserID.Load()
				if userID == 0 {
					continue
				}
				stats := t.Conn.ConnectionStats()
				err := st.AddConnSample(ctx, store.ConnSample{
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
				})
				// A missed sample is not worth stopping the server for.
				if err != nil && ctx.Err() == nil {
					slog.Error("sample connection", "conn", t.ID, "err", err)
				}
			}
		}
	}
}
