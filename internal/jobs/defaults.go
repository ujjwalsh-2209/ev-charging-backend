package jobs

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/chargers"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/config"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/payments"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/wallet"
)

const (
	OfflineCheckInterval = 30 * time.Second
	ChargerStaleAfter    = 90 * time.Second
	ReaperInterval       = 30 * time.Second
	LedgerCheckInterval  = time.Hour
	CleanupInterval      = 24 * time.Hour
	OCPPLogRetention     = 7 * 24 * time.Hour
)

// DefaultJobs is the complete background set. The API can run it in
// development; production runs it in cmd/worker so web traffic and maintenance
// scale independently.
func DefaultJobs(
	cfg *config.Config,
	pool *pgxpool.Pool,
	chargerSvc *chargers.Service,
	sessionLister SessionLister,
	sessionCloser SessionCloser,
	walletSvc *wallet.Service,
	paymentSvc *payments.Service,
) []Job {
	return []Job{
		{
			Name:   "offline-detector",
			LockID: 1001,
			Every:  OfflineCheckInterval,
			Run: func(ctx context.Context) error {
				_, err := chargerSvc.MarkStaleOffline(ctx, time.Now().UTC().Add(-ChargerStaleAfter))
				return err
			},
		},
		{
			Name:   "session-reaper",
			LockID: 1002,
			Every:  ReaperInterval,
			Run: func(ctx context.Context) error {
				_, err := ReapOnce(ctx, sessionLister, sessionCloser,
					cfg.StuckStartAfter, cfg.SessionSilentFor, time.Now().UTC())
				return err
			},
		},
		{
			Name:   "payment-reconciliation",
			LockID: 1003,
			Every:  5 * time.Minute,
			Run: func(ctx context.Context) error {
				_, err := paymentSvc.ReconcilePending(ctx, int(cfg.ReconcileAfter.Minutes()))
				return err
			},
		},
		{
			Name:   "ledger-check",
			LockID: 1004,
			Every:  LedgerCheckInterval,
			Run: func(ctx context.Context) error {
				return LedgerCheck(ctx, walletSvc)
			},
		},
		{
			Name:   "cleanup",
			LockID: 1005,
			Every:  CleanupInterval,
			Run: func(ctx context.Context) error {
				return Cleanup(ctx, pool, OCPPLogRetention)
			},
		},
	}
}
