package store

import (
	"context"
	"fmt"
	"time"
)

// ConnSample is what a QUIC connection measured up to Time. The counters are
// totals since the connection began.
type ConnSample struct {
	ConnID                                    string
	UserID                                    int64
	Time                                      time.Time
	MinRTT, LatestRTT, SmoothedRTT, RTTVar    time.Duration
	BytesSent, BytesReceived, BytesLost       uint64
	PacketsSent, PacketsReceived, PacketsLost uint64
}

const sampleColumns = `conn_id, user_id, ts, min_rtt_us, latest_rtt_us, srtt_us, rttvar_us,
	bytes_sent, bytes_received, bytes_lost, packets_sent, packets_received, packets_lost`

// AddConnSample records sample, to the second and the microsecond. It replaces
// an earlier one of the same connection and second.
func (s *Store) AddConnSample(ctx context.Context, sample ConnSample) error {
	_, err := s.db.ExecContext(ctx, `INSERT OR REPLACE INTO conn_samples (`+sampleColumns+`)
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

// ConnSamples returns up to limit samples, the newest first.
func (s *Store) ConnSamples(ctx context.Context, limit int) ([]ConnSample, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+sampleColumns+` FROM conn_samples
		ORDER BY ts DESC, conn_id LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("list samples: %w", err)
	}
	defer rows.Close()
	var samples []ConnSample
	for rows.Next() {
		var c ConnSample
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

// DeleteConnSamplesBefore discards the samples taken before t.
func (s *Store) DeleteConnSamplesBefore(ctx context.Context, t time.Time) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM conn_samples WHERE ts < ?`, t.Unix()); err != nil {
		return fmt.Errorf("delete samples before %s: %w", t.Format(time.RFC3339), err)
	}
	return nil
}
