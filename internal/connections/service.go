package connections

import (
	"context"
	"log/slog"
	"time"

	"github.com/paulosergioamorim/networking-quic-go/internal/database"
)

// Service keeps the history of what connections measured.
type Service struct{ repository }

func NewService(db *database.DB) *Service {
	return &Service{repository{db}}
}

// Record stores, every interval, a sample of each connection of reg with a logged
// in user, until ctx is done. It discards samples older than retention, unless
// that is zero or less.
func (s *Service) Record(ctx context.Context, reg *Registry, interval, retention time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if retention > 0 {
				err := s.DeleteSamplesBefore(ctx, now.Add(-retention))
				if err != nil && ctx.Err() == nil {
					slog.Error("discard old samples", "err", err)
				}
			}
			for _, t := range reg.List() {
				userID := t.UserID.Load()
				if userID == 0 {
					continue
				}
				// A missed sample is not worth stopping the server for.
				if err := s.AddSample(ctx, t.sample(userID, now)); err != nil && ctx.Err() == nil {
					slog.Error("sample connection", "conn", t.ID, "err", err)
				}
			}
		}
	}
}
