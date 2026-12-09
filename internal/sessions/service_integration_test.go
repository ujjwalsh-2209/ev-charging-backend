//go:build integration

package sessions_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/database"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/invoices"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/sessions"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/testutil"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/wallet"
)

const testTariff = `{"default_price_per_kwh_paise":1800,"rules":[],"service_fee_paise":0,"idle_fee_per_min_paise":0,"idle_grace_min":0,"gst_percent":18}`

func newActiveSession(t *testing.T, pool interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, userID, connectorID int64, key string, hold int64) int64 {
	t.Helper()
	var id int64
	err := pool.QueryRow(context.Background(), `
		INSERT INTO sessions (user_id, connector_id, status, id_tag, idempotency_key, tariff_snapshot,
		                      hold_amount_paise, start_meter_wh, started_at)
		VALUES ($1, $2, 'active', $3, $4, $5::jsonb, $6, 0, now())
		RETURNING id`, userID, connectorID, "TAG-"+key, key, testTariff, hold).Scan(&id)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	return id
}

func TestForceCloseBillsAndCaptures(t *testing.T) {
	pool := testutil.NewPool(t)
	ctx := context.Background()
	userID := testutil.CreateUser(t, pool)
	connectorID, _ := testutil.CreateConnector(t, pool)
	walletSvc := wallet.NewService(pool)
	svc := sessions.NewService(sessions.ServiceConfig{Pool: pool, Wallet: walletSvc, HoldPaise: 20000})

	paymentID := testutil.CreatePayment(t, pool, userID, "p1", 50000)
	if err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		return walletSvc.Topup(ctx, tx, userID, paymentID, 50000)
	}); err != nil {
		t.Fatal(err)
	}
	sessionID := newActiveSession(t, pool, userID, connectorID, "s1", 20000)
	if err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		return walletSvc.Hold(ctx, tx, userID, sessionID, 20000)
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Exec(ctx, `INSERT INTO meter_values (session_id, recorded_at, energy_wh, power_w) VALUES ($1, $2, 2000, 1000)`,
		sessionID, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}

	if err := svc.ForceClose(ctx, sessionID, "no_meter_values"); err != nil {
		t.Fatal(err)
	}

	session, err := svc.Get(ctx, userID, sessionID)
	if err != nil {
		t.Fatal(err)
	}
	if session.Status != sessions.StatusCompleted {
		t.Fatalf("status = %s, want completed", session.Status)
	}
	if session.AmountPaise != 4248 {
		t.Fatalf("amount = %d, want 4248", session.AmountPaise)
	}
	if session.EnergyWh != 2000 {
		t.Fatalf("energy = %d, want 2000", session.EnergyWh)
	}

	w, _ := walletSvc.Get(ctx, userID)
	if w.HeldPaise != 0 {
		t.Fatalf("held = %d, want 0", w.HeldPaise)
	}
	if w.BalancePaise != 50000-4248 {
		t.Fatalf("balance = %d, want %d", w.BalancePaise, 50000-4248)
	}

	inv, err := invoices.NewRepository(pool).GetBySessionAndUser(ctx, sessionID, userID)
	if err != nil {
		t.Fatal(err)
	}
	if inv.TotalPaise != 4248 {
		t.Fatalf("invoice total = %d, want 4248", inv.TotalPaise)
	}
}

func TestFailStuckStartReleasesHold(t *testing.T) {
	pool := testutil.NewPool(t)
	ctx := context.Background()
	userID := testutil.CreateUser(t, pool)
	connectorID, _ := testutil.CreateConnector(t, pool)
	walletSvc := wallet.NewService(pool)
	svc := sessions.NewService(sessions.ServiceConfig{Pool: pool, Wallet: walletSvc, HoldPaise: 20000})

	paymentID := testutil.CreatePayment(t, pool, userID, "p1", 50000)
	_ = database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		return walletSvc.Topup(ctx, tx, userID, paymentID, 50000)
	})

	var sessionID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO sessions (user_id, connector_id, status, id_tag, idempotency_key, tariff_snapshot, hold_amount_paise)
		VALUES ($1, $2, 'starting', 'TAG-s2', 's2', $3::jsonb, 20000) RETURNING id`,
		userID, connectorID, testTariff).Scan(&sessionID)
	if err != nil {
		t.Fatal(err)
	}
	if err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		return walletSvc.Hold(ctx, tx, userID, sessionID, 20000)
	}); err != nil {
		t.Fatal(err)
	}

	if err := svc.FailStuckStart(ctx, sessionID); err != nil {
		t.Fatal(err)
	}
	w, _ := walletSvc.Get(ctx, userID)
	if w.HeldPaise != 0 || w.BalancePaise != 50000 {
		t.Fatalf("wallet = %+v, want hold released", w)
	}
}
