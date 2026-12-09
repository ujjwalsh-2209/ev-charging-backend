//go:build integration

package payments_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/payments"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/testutil"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/wallet"
)

func setup(t *testing.T) (*payments.Service, *payments.MockGateway, *wallet.Service, int64) {
	t.Helper()
	pool := testutil.NewPool(t)
	gateway := payments.NewMockGateway("test_secret")
	walletSvc := wallet.NewService(pool)
	svc := payments.NewService(pool, gateway, walletSvc)
	userID := testutil.CreateUser(t, pool)
	return svc, gateway, walletSvc, userID
}

func TestTopUpIdempotency(t *testing.T) {
	svc, _, _, userID := setup(t)
	ctx := context.Background()

	first, order, err := svc.CreateTopUp(ctx, userID, 50000, "same-key")
	if err != nil {
		t.Fatal(err)
	}
	if order == nil || order.GatewayOrderID == "" {
		t.Fatal("expected a gateway order")
	}
	second, _, err := svc.CreateTopUp(ctx, userID, 50000, "same-key")
	if err != nil {
		t.Fatal(err)
	}
	if second.ID != first.ID {
		t.Fatalf("second payment id = %d, want %d", second.ID, first.ID)
	}
}

func TestWebhookCreditsExactlyOnce(t *testing.T) {
	svc, gateway, walletSvc, userID := setup(t)
	ctx := context.Background()

	payment, order, err := svc.CreateTopUp(ctx, userID, 50000, "topup-1")
	if err != nil {
		t.Fatal(err)
	}
	body, headers, err := gateway.BuildWebhook(order.GatewayOrderID, "pay_1", payment.AmountPaise)
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := svc.HandleWebhook(ctx, headers, body); err != nil {
				t.Errorf("duplicate webhook error: %v", err)
			}
		}()
	}
	wg.Wait()

	w, err := walletSvc.Get(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	if w.BalancePaise != 50000 {
		t.Fatalf("balance = %d, want 50000", w.BalancePaise)
	}
}

func TestWebhookRejectsBadSignature(t *testing.T) {
	svc, gateway, walletSvc, userID := setup(t)
	ctx := context.Background()

	payment, order, _ := svc.CreateTopUp(ctx, userID, 50000, "topup-1")
	body, headers, _ := gateway.BuildWebhook(order.GatewayOrderID, "pay_1", payment.AmountPaise)
	headers.Set("X-Signature", "deadbeef")

	err := svc.HandleWebhook(ctx, headers, body)
	if !errors.Is(err, payments.ErrBadSignature) {
		t.Fatalf("error = %v, want ErrBadSignature", err)
	}
	w, _ := walletSvc.Get(ctx, userID)
	if w.BalancePaise != 0 {
		t.Fatalf("balance = %d, want 0", w.BalancePaise)
	}
}

func TestWebhookRejectsAmountMismatch(t *testing.T) {
	svc, gateway, walletSvc, userID := setup(t)
	ctx := context.Background()

	payment, order, _ := svc.CreateTopUp(ctx, userID, 50000, "topup-1")
	body, headers, _ := gateway.BuildWebhook(order.GatewayOrderID, "pay_1", payment.AmountPaise+1)

	err := svc.HandleWebhook(ctx, headers, body)
	if !errors.Is(err, payments.ErrAmountMismatch) {
		t.Fatalf("error = %v, want ErrAmountMismatch", err)
	}
	w, _ := walletSvc.Get(ctx, userID)
	if w.BalancePaise != 0 {
		t.Fatalf("balance = %d, want 0", w.BalancePaise)
	}
}
