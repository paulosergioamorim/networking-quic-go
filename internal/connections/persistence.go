package connections

import (
	"context"
	"fmt"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/database"
)

// repository holds the samples, in the table conn_samples.
type repository struct{ db *database.DB }

const sampleColumns = `conn_id, user_id, ts, min_rtt_us, latest_rtt_us, srtt_us, rttvar_us,
	bytes_sent, bytes_received, bytes_lost, packets_sent, packets_received, packets_lost`

// AddSample records sample, to the second and the microsecond. It replaces
// an earlier one of the same connection and second.
func (r repository) AddSample(ctx context.Context, sample Sample) error {
	_, err := r.db.ExecContext(ctx, `INSERT OR REPLACE INTO conn_samples (`+sampleColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sample.ConnID, sample.UserID, sample.Time.Unix(),
		sample.MinRTT.Microseconds(), sample.LatestRTT.Microseconds(),
		sample.SmoothedRTT.Microseconds(), sample.RTTVar.Microseconds(),
		sample.BytesSent, sample.BytesReceived, sample.BytesLost,
		sample.PacketsSent, sample.PacketsReceived, sample.PacketsLost)
	if err != nil {
		return fmt.Errorf("add sample of connection %s: %w", sample.ConnID, err)
	}
	return nil
}

// Samples returns up to limit samples, the newest first.
func (r repository) Samples(ctx context.Context, limit int) ([]Sample, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+sampleColumns+` FROM conn_samples
		ORDER BY ts DESC, conn_id LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("list samples: %w", err)
	}
	defer rows.Close()
	var samples []Sample
	for rows.Next() {
		var c Sample
		var ts, minRTT, latestRTT, smoothedRTT, rttVar int64
		if err := rows.Scan(&c.ConnID, &c.UserID, &ts, &minRTT, &latestRTT, &smoothedRTT, &rttVar,
			&c.BytesSent, &c.BytesReceived, &c.BytesLost,
			&c.PacketsSent, &c.PacketsReceived, &c.PacketsLost); err != nil {
			return nil, fmt.Errorf("list samples: %w", err)
		}
		c.Time = time.Unix(ts, 0)
		c.MinRTT = time.Duration(minRTT) * time.Microsecond
		c.LatestRTT = time.Duration(latestRTT) * time.Microsecond
		c.SmoothedRTT = time.Duration(smoothedRTT) * time.Microsecond
		c.RTTVar = time.Duration(rttVar) * time.Microsecond
		samples = append(samples, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list samples: %w", err)
	}
	return samples, nil
}

// DeleteSamplesBefore discards the samples taken before t.
func (r repository) DeleteSamplesBefore(ctx context.Context, t time.Time) error {
	if _, err := r.db.ExecContext(ctx, `DELETE FROM conn_samples WHERE ts < ?`, t.Unix()); err != nil {
		return fmt.Errorf("delete samples before %s: %w", t.Format(time.RFC3339), err)
	}
	return nil
}
