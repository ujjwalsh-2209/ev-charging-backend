package jobs

import (
	"context"
	"log/slog"
	"time"
)

type OfflineMarker interface {
	MarkStaleOffline(ctx context.Context, olderThan time.Time) (int, error)
}

func RunOfflineDetector(ctx context.Context, svc OfflineMarker, every, staleAfter time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			runCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			n, err := svc.MarkStaleOffline(runCtx, time.Now().UTC().Add(-staleAfter))
			cancel()
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				slog.Error("offline detector failed", "error", err)
				continue
			}
			if n > 0 {
				slog.Info("chargers marked offline", "count", n)
			}
		}
	}
}
