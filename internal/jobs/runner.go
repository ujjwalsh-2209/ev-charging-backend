package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Job is one scheduled background task. LockID must be unique across the
// system; Postgres advisory locks ensure only one worker runs it at a time.
type Job struct {
	Name   string
	LockID int64
	Every  time.Duration
	Run    func(ctx context.Context) error
}

// RunAll starts every job on its own ticker and blocks until ctx is cancelled.
// Each run happens immediately at startup, then on the schedule.
func RunAll(ctx context.Context, pool *pgxpool.Pool, list []Job) {
	for _, j := range list {
		go loop(ctx, pool, j)
	}
	<-ctx.Done()
}

func loop(ctx context.Context, pool *pgxpool.Pool, j Job) {
	runLocked(ctx, pool, j)
	t := time.NewTicker(j.Every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			runLocked(ctx, pool, j)
		}
	}
}

func runLocked(ctx context.Context, pool *pgxpool.Pool, j Job) {
	runCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	conn, err := pool.Acquire(runCtx)
	if err != nil {
		slog.Warn("job could not acquire connection", "job", j.Name, "error", err)
		return
	}
	defer conn.Release()

	var got bool
	if err := conn.QueryRow(runCtx, `SELECT pg_try_advisory_lock($1)`, j.LockID).Scan(&got); err != nil || !got {
		return // another worker owns this job right now
	}
	defer func() {
		_, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, j.LockID)
	}()

	start := time.Now()
	if err := j.Run(runCtx); err != nil {
		slog.Error("job failed", "job", j.Name, "error", err, "duration_ms", time.Since(start).Milliseconds())
		return
	}
	slog.Info("job finished", "job", j.Name, "duration_ms", time.Since(start).Milliseconds())
}
