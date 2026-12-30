package admin

import (
	"cmp"
	"context"
	"slices"

	"github.com/paulosergioamorim/networking-quic-go/internal/accounts"
	"github.com/paulosergioamorim/networking-quic-go/internal/connections"
	"github.com/paulosergioamorim/networking-quic-go/internal/songs"
)

// Service is what admins do across the other features.
type Service struct {
	users   *accounts.Service
	catalog *songs.Service
	history *connections.Service
}

func NewService(users *accounts.Service, catalog *songs.Service, history *connections.Service) *Service {
	return &Service{users, catalog, history}
}

// Report describes the connections active and the latest samples recorded.
func (s *Service) Report(ctx context.Context, active []*connections.TrackedConn) (Report, error) {
	names := map[int64]string{0: ""} // no user yet
	username := func(id int64) (string, error) {
		if name, ok := names[id]; ok {
			return name, nil
		}
		name, err := s.users.Username(ctx, id)
		names[id] = name
		return name, err
	}

	var report Report
	for _, t := range active {
		name, err := username(t.UserID.Load())
		if err != nil {
			return Report{}, err
		}
		report.Conns = append(report.Conns, Conn{User: name, Addr: t.Conn.RemoteAddr().String(), Stats: t.Conn.ConnectionStats()})
	}
	slices.SortFunc(report.Conns, func(a, b Conn) int {
		return cmp.Or(cmp.Compare(a.User, b.User), cmp.Compare(a.Addr, b.Addr))
	})

	samples, err := s.history.Samples(ctx, historySize)
	if err != nil {
		return Report{}, err
	}
	for _, sample := range samples {
		name, err := username(sample.UserID)
		if err != nil {
			return Report{}, err
		}
		report.History = append(report.History, Sample{User: name, Sample: sample})
	}
	return report, nil
}
