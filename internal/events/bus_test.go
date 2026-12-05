package events

import (
	"testing"
	"time"
)

func TestBusPublishSubscribeAndSlowConsumer(t *testing.T) {
	bus := NewBus()
	fast := bus.Subscribe(4)
	slow := bus.Subscribe(1)
	defer bus.Unsubscribe(fast)
	defer bus.Unsubscribe(slow)

	for i := range 3 {
		bus.Publish(Event{
			Type:              ConnectorStatusChanged,
			ChargerExternalID: "DEL-CP-001",
			ConnectorNumber:   i + 1,
			At:                time.Now().UTC(),
		})
	}

	for i := range 3 {
		ev := <-fast
		if ev.ConnectorNumber != i+1 {
			t.Fatalf("got connector %d, want %d", ev.ConnectorNumber, i+1)
		}
	}

	// Slow subscriber keeps first event and drops overflow without blocking Publish.
	ev := <-slow
	if ev.ConnectorNumber != 1 {
		t.Fatalf("slow got connector %d, want 1", ev.ConnectorNumber)
	}
	select {
	case extra := <-slow:
		t.Fatalf("unexpected extra event in slow buffer: %+v", extra)
	default:
	}
}
