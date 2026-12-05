package chargers

import (
	"context"
	"time"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/events"
)

type ChargerStore interface {
	MarkOnline(ctx context.Context, externalID string, at time.Time) (int64, error)
	UpdateHeartbeat(ctx context.Context, externalID string, at time.Time) (int64, error)
	UpdateConnectorStatus(ctx context.Context, externalID string, connectorNumber int, status, errorCode string, at time.Time) (bool, error)
	MarkStaleOffline(ctx context.Context, olderThan time.Time) ([]OfflineCharger, error)
	GetByID(ctx context.Context, id int64) (*Charger, error)
}

type Service struct {
	repo ChargerStore
	bus  *events.Bus
}

func NewService(repo ChargerStore, bus *events.Bus) *Service {
	return &Service{repo: repo, bus: bus}
}

func (s *Service) ChargerBooted(ctx context.Context, externalID string, at time.Time) error {
	if _, err := s.repo.MarkOnline(ctx, externalID, at); err != nil {
		return err
	}
	if s.bus != nil {
		s.bus.Publish(events.Event{
			Type:              events.ChargerOnline,
			ChargerExternalID: externalID,
			At:                at,
		})
	}
	return nil
}

func (s *Service) Heartbeat(ctx context.Context, externalID string, at time.Time) error {
	_, err := s.repo.UpdateHeartbeat(ctx, externalID, at)
	return err
}

func (s *Service) ConnectorStatus(ctx context.Context, externalID string, connector int, status, errorCode string, at time.Time) error {
	updated, err := s.repo.UpdateConnectorStatus(ctx, externalID, connector, status, errorCode, at)
	if err != nil || !updated {
		return err
	}
	if s.bus != nil {
		s.bus.Publish(events.Event{
			Type:              events.ConnectorStatusChanged,
			ChargerExternalID: externalID,
			ConnectorNumber:   connector,
			Status:            status,
			ErrorCode:         errorCode,
			At:                at,
		})
		if status == StatusFaulted {
			s.bus.Publish(events.Event{
				Type:              events.FaultReported,
				ChargerExternalID: externalID,
				ConnectorNumber:   connector,
				Status:            status,
				ErrorCode:         errorCode,
				At:                at,
			})
		}
	}
	return nil
}

func (s *Service) MarkStaleOffline(ctx context.Context, olderThan time.Time) (int, error) {
	offline, err := s.repo.MarkStaleOffline(ctx, olderThan)
	if err != nil {
		return 0, err
	}
	if s.bus != nil {
		now := time.Now().UTC()
		for _, ch := range offline {
			s.bus.Publish(events.Event{
				Type:              events.ChargerOffline,
				ChargerExternalID: ch.ExternalID,
				At:                now,
			})
		}
	}
	return len(offline), nil
}

func (s *Service) Get(ctx context.Context, id int64) (*Charger, error) {
	return s.repo.GetByID(ctx, id)
}
