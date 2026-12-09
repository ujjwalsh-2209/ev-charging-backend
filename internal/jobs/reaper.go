package jobs

import (
	"context"
	"log/slog"
	"time"
)

// SessionLister finds sessions whose lifecycle has stalled.
type SessionLister interface {
	ListStuckStarts(ctx context.Context, olderThan time.Time) ([]int64, error)
	ListSilentSessions(ctx context.Context, silentBefore time.Time) ([]int64, error)
}

// SessionCloser repairs stalled sessions through the service, never with raw
// SQL, so wallet and invoice rules still apply.
type SessionCloser interface {
	FailStuckStart(ctx context.Context, sessionID int64) error
	ForceClose(ctx context.Context, sessionID int64, reason string) error
}

// ReapOnce fails starts that never became active and force-closes sessions that
// have stopped reporting meter values.
func ReapOnce(ctx context.Context, lister SessionLister, closer SessionCloser, stuckAfter, silentFor time.Duration, now time.Time) (int, error) {
	repaired := 0

	stuck, err := lister.ListStuckStarts(ctx, now.Add(-stuckAfter))
	if err != nil {
		return repaired, err
	}
	for _, id := range stuck {
		if err := closer.FailStuckStart(ctx, id); err != nil {
			slog.Error("reaper failed stuck start", "session_id", id, "error", err)
			continue
		}
		slog.Info("reaper failed stuck start", "session_id", id)
		repaired++
	}

	silent, err := lister.ListSilentSessions(ctx, now.Add(-silentFor))
	if err != nil {
		return repaired, err
	}
	for _, id := range silent {
		if err := closer.ForceClose(ctx, id, "no_meter_values"); err != nil {
			slog.Error("reaper could not close silent session", "session_id", id, "error", err)
			continue
		}
		slog.Info("reaper closed silent session", "session_id", id)
		repaired++
	}
	return repaired, nil
}
