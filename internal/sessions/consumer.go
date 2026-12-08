package sessions

import (
	"context"
	"log/slog"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/events"
)

// RunConsumer reads meter values from the event bus and updates sessions.
// Informational events are lossy by design; StartTransaction and StopTransaction
// reach the session service directly from the OCPP handler.
func (s *Service) RunConsumer(ctx context.Context, ch <-chan events.Event) {
	for {
		select {
		case <-ctx.Done():
			return
		case e, ok := <-ch:
			if !ok {
				return
			}
			if e.Type != events.MeterValue {
				continue
			}
			if err := s.RecordMeterValue(ctx, e.TransactionID, e.At, e.EnergyWh, e.PowerW); err != nil {
				slog.Error("record meter value", "session_id", e.TransactionID, "error", err)
			}
		}
	}
}
