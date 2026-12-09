package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/metrics"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/wallet"
)

// LedgerCheck verifies that every wallet balance equals the sum of its ledger.
func LedgerCheck(ctx context.Context, w *wallet.Service) error {
	mismatches, err := w.CheckIntegrity(ctx)
	if err != nil {
		return err
	}
	for _, m := range mismatches {
		metrics.LedgerMismatch.Inc()
		slog.Error("ledger mismatch",
			"wallet_id", m.WalletID,
			"user_id", m.UserID,
			"balance_paise", m.BalancePaise,
			"ledger_balance_paise", m.LedgerBalance,
		)
	}
	return nil
}

// Cleanup removes operational logs older than the retention window.
func Cleanup(ctx context.Context, pool *pgxpool.Pool, keep time.Duration) error {
	cutoff := time.Now().UTC().Add(-keep)
	if _, err := pool.Exec(ctx, `DELETE FROM ocpp_messages WHERE received_at < $1`, cutoff); err != nil {
		return err
	}
	return nil
}
