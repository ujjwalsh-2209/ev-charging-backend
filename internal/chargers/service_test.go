package chargers

import (
	"context"
	"testing"
	"time"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/events"
)

type stubChargerStore struct {
	updatedStatus bool
	offlineList   []OfflineCharger
	err           error
}

func (s *stubChargerStore) MarkOnline(_ context.Context, _ string, _ time.Time) (int64, error) {
	return 1, s.err
}

func (s *stubChargerStore) UpdateHeartbeat(_ context.Context, _ string, _ time.Time) (int64, error) {
	return 1, s.err
}

func (s *stubChargerStore) UpdateConnectorStatus(_ context.Context, _ string, _ int, _, _ string, _ time.Time) (bool, error) {
	return s.updatedStatus, s.err
}

func (s *stubChargerStore) MarkStaleOffline(_ context.Context, _ time.Time) ([]OfflineCharger, error) {
	return s.offlineList, s.err
}

func (s *stubChargerStore) GetByID(_ context.Context, _ int64) (*Charger, error) {
	return nil, s.err
}

func TestServicePublishesEvents(t *testing.T) {
	bus := events.NewBus()
	sub := bus.Subscribe(8)
	defer bus.Unsubscribe(sub)

	store := &stubChargerStore{
		updatedStatus: true,
		offlineList:   []OfflineCharger{{ID: 1, ExternalID: "DEL-CP-001"}},
	}
	svc := NewService(store, bus)
	now := time.Now().UTC()

	if err := svc.ChargerBooted(context.Background(), "DEL-CP-001", now); err != nil {
		t.Fatal(err)
	}
	if ev := <-sub; ev.Type != events.ChargerOnline || ev.ChargerExternalID != "DEL-CP-001" {
		t.Fatalf("unexpected boot event: %+v", ev)
	}

	if err := svc.ConnectorStatus(context.Background(), "DEL-CP-001", 1, StatusFaulted, "GroundFailure", now); err != nil {
		t.Fatal(err)
	}
	if ev := <-sub; ev.Type != events.ConnectorStatusChanged || ev.Status != StatusFaulted {
		t.Fatalf("unexpected status event: %+v", ev)
	}
	if ev := <-sub; ev.Type != events.FaultReported || ev.ErrorCode != "GroundFailure" {
		t.Fatalf("unexpected fault event: %+v", ev)
	}

	// Out-of-order stale update should not emit an event.
	store.updatedStatus = false
	if err := svc.ConnectorStatus(context.Background(), "DEL-CP-001", 1, StatusAvailable, "", now.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	select {
	case ev := <-sub:
		t.Fatalf("expected no event for stale update, got %+v", ev)
	default:
	}

	n, err := svc.MarkStaleOffline(context.Background(), now)
	if err != nil || n != 1 {
		t.Fatalf("MarkStaleOffline = (%d, %v), want (1, nil)", n, err)
	}
	if ev := <-sub; ev.Type != events.ChargerOffline || ev.ChargerExternalID != "DEL-CP-001" {
		t.Fatalf("unexpected offline event: %+v", ev)
	}
}
