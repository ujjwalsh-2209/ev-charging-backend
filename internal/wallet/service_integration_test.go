//go:build integration

package wallet_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/database"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/testutil"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/wallet"
)

func TestLedgerHappyPath(t *testing.T) {
	pool := testutil.NewPool(t)
	svc := wallet.NewService(pool)
	ctx := context.Background()
	userID := testutil.CreateUser(t, pool)
	connectorID, _ := testutil.CreateConnector(t, pool)
	sessionID := testutil.CreateSession(t, pool, userID, connectorID, "s1", 20000)
	paymentID := testutil.CreatePayment(t, pool, userID, "p1", 50000)

	if err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		return svc.Topup(ctx, tx, userID, paymentID, 50000)
	}); err != nil {
		t.Fatal(err)
	}
	if err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		return svc.Hold(ctx, tx, userID, sessionID, 20000)
	}); err != nil {
		t.Fatal(err)
	}

	w, err := svc.Get(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	if w.BalancePaise != 50000 || w.HeldPaise != 20000 || w.AvailablePaise != 30000 {
		t.Fatalf("wallet = %+v", w)
	}

	if err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		return svc.Capture(ctx, tx, userID, sessionID, 20000, 7500)
	}); err != nil {
		t.Fatal(err)
	}
	w, _ = svc.Get(ctx, userID)
	if w.BalancePaise != 42500 || w.HeldPaise != 0 {
		t.Fatalf("after capture wallet = %+v", w)
	}

	entries, err := svc.List(ctx, userID, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 { // topup, hold, capture
		t.Fatalf("ledger has %d entries, want 3: %+v", len(entries), entries)
	}

	mismatches, err := svc.CheckIntegrity(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(mismatches) != 0 {
		t.Fatalf("ledger mismatch: %+v", mismatches)
	}
}

func TestHoldMoreThanAvailableWritesNothing(t *testing.T) {
	pool := testutil.NewPool(t)
	svc := wallet.NewService(pool)
	ctx := context.Background()
	userID := testutil.CreateUser(t, pool)
	connectorID, _ := testutil.CreateConnector(t, pool)
	sessionID := testutil.CreateSession(t, pool, userID, connectorID, "s1", 50000)
	paymentID := testutil.CreatePayment(t, pool, userID, "p1", 10000)
	_ = database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		return svc.Topup(ctx, tx, userID, paymentID, 10000)
	})

	err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		return svc.Hold(ctx, tx, userID, sessionID, 50000)
	})
	if !errors.Is(err, wallet.ErrInsufficientBalance) {
		t.Fatalf("hold error = %v, want ErrInsufficientBalance", err)
	}
	w, _ := svc.Get(ctx, userID)
	if w.HeldPaise != 0 || w.BalancePaise != 10000 {
		t.Fatalf("wallet changed after rejected hold: %+v", w)
	}
}

func TestDuplicateHoldIsIdempotent(t *testing.T) {
	pool := testutil.NewPool(t)
	svc := wallet.NewService(pool)
	ctx := context.Background()
	userID := testutil.CreateUser(t, pool)
	connectorID, _ := testutil.CreateConnector(t, pool)
	sessionID := testutil.CreateSession(t, pool, userID, connectorID, "s1", 20000)
	paymentID := testutil.CreatePayment(t, pool, userID, "p1", 50000)
	_ = database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		return svc.Topup(ctx, tx, userID, paymentID, 50000)
	})

	for i := 0; i < 3; i++ {
		if err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
			return svc.Hold(ctx, tx, userID, sessionID, 20000)
		}); err != nil {
			t.Fatal(err)
		}
	}
	w, _ := svc.Get(ctx, userID)
	if w.HeldPaise != 20000 {
		t.Fatalf("held = %d, want 20000", w.HeldPaise)
	}
}

func TestConcurrentHoldsNeverOverdraw(t *testing.T) {
	pool := testutil.NewPool(t)
	svc := wallet.NewService(pool)
	ctx := context.Background()
	userID := testutil.CreateUser(t, pool)
	connectorID, _ := testutil.CreateConnector(t, pool)

	paymentID := testutil.CreatePayment(t, pool, userID, "p1", 100000)
	_ = database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		return svc.Topup(ctx, tx, userID, paymentID, 100000)
	})

	const workers = 10
	sessionIDs := make([]int64, workers)
	for i := range sessionIDs {
		sessionIDs[i] = testutil.CreateSession(t, pool, userID, connectorID, "s"+string(rune('a'+i)), 40000)
	}

	var ok atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(id int64) {
			defer wg.Done()
			err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
				return svc.Hold(ctx, tx, userID, id, 40000)
			})
			if err == nil {
				ok.Add(1)
			} else if !errors.Is(err, wallet.ErrInsufficientBalance) {
				t.Errorf("unexpected hold error: %v", err)
			}
		}(sessionIDs[i])
	}
	wg.Wait()

	if got := ok.Load(); got != 2 {
		t.Fatalf("successful holds = %d, want 2", got)
	}
	w, _ := svc.Get(ctx, userID)
	if w.HeldPaise != 80000 || w.AvailablePaise != 20000 || w.BalancePaise < 0 {
		t.Fatalf("wallet after race = %+v", w)
	}
	mismatches, _ := svc.CheckIntegrity(ctx)
	if len(mismatches) != 0 {
		t.Fatalf("ledger mismatch: %+v", mismatches)
	}
}
