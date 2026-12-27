package tracking

import (
	"context"
	"log/slog"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/store"
)

// Sample records in st, every interval, what each connection of reg with a
// logged in user measures, until ctx is done. It discards samples older than
// retention, unless that is zero or less.
func (reg *Registry) Sample(ctx context.Context, st *store.Store, interval, retention time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if retention > 0 {
				err := st.DeleteConnSamplesBefore(ctx, now.Add(-retention))
				if err != nil && ctx.Err() == nil {
					slog.Error("discard old samples", "err", err)
				}
			}
			for _, t := range reg.List() {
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
