package payments

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/database"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/wallet"
)

const (
	minTopUpPaise = 1_000     // Rs 10
	maxTopUpPaise = 5_000_000 // Rs 50,000
)

var ErrIdempotencyRequired = errors.New("Idempotency-Key header is required")

type Service struct {
	pool    *pgxpool.Pool
	gateway Gateway
	wallet  *wallet.Service
}

func NewService(pool *pgxpool.Pool, gateway Gateway, walletSvc *wallet.Service) *Service {
	return &Service{pool: pool, gateway: gateway, wallet: walletSvc}
}

const paymentColumns = `id, user_id, gateway, COALESCE(gateway_order_id, ''), COALESCE(gateway_payment_id, ''),
	amount_paise, status, method, created_at, updated_at`

func scanPayment(row pgx.Row) (*Payment, error) {
	var p Payment
	if err := row.Scan(&p.ID, &p.UserID, &p.Gateway, &p.GatewayOrderID, &p.GatewayPaymentID,
		&p.AmountPaise, &p.Status, &p.Method, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Service) CreateTopUp(ctx context.Context, userID, amountPaise int64, idempotencyKey string) (*Payment, *Order, error) {
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if idempotencyKey == "" {
		return nil, nil, ErrIdempotencyRequired
	}
	if amountPaise < minTopUpPaise || amountPaise > maxTopUpPaise {
		return nil, nil, fmt.Errorf("%w: amount must be between %d and %d paise", ErrInvalidAmount, minTopUpPaise, maxTopUpPaise)
	}

	var (
		payment *Payment
		created bool
	)
	err := database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		existing, err := scanPayment(tx.QueryRow(ctx,
			`SELECT `+paymentColumns+` FROM payments WHERE user_id = $1 AND idempotency_key = $2`,
			userID, idempotencyKey))
		if err == nil {
			payment = existing
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("lookup payment: %w", err)
		}

		payment, err = scanPayment(tx.QueryRow(ctx, `
			INSERT INTO payments (user_id, gateway, idempotency_key, amount_paise, status, method)
			VALUES ($1, $2, $3, $4, $5, 'upi')
			RETURNING `+paymentColumns,
			userID, s.gateway.Name(), idempotencyKey, amountPaise, StatusCreated))
		if err != nil {
			return fmt.Errorf("insert payment: %w", err)
		}
		created = true
		return nil
	})
	if err != nil {
		// Two concurrent requests with the same key can both miss the lookup.
		// The loser sees a unique violation; resolve it to the winner's row.
		if isUniqueViolation(err) {
			if existing, getErr := s.findByKey(ctx, userID, idempotencyKey); getErr == nil {
				return existing, orderFromPayment(existing), nil
			}
		}
		return nil, nil, err
	}

	// The key was already used. Return the original order, if it exists.
	if !created {
		return payment, orderFromPayment(payment), nil
	}

	order, err := s.gateway.CreateOrder(ctx, amountPaise, fmt.Sprintf("topup-%d", payment.ID))
	if err != nil {
		_, _ = s.pool.Exec(ctx, `UPDATE payments SET status = $2, updated_at = now() WHERE id = $1`, payment.ID, StatusFailed)
		return nil, nil, fmt.Errorf("%w: %v", ErrGateway, err)
	}

	payment, err = scanPayment(s.pool.QueryRow(ctx, `
		UPDATE payments SET gateway_order_id = $2, status = $3, updated_at = now()
		WHERE id = $1
		RETURNING `+paymentColumns, payment.ID, order.GatewayOrderID, StatusPending))
	if err != nil {
		return nil, nil, fmt.Errorf("activate payment: %w", err)
	}
	return payment, &order, nil
}

func orderFromPayment(p *Payment) *Order {
	if p == nil || p.GatewayOrderID == "" {
		return nil
	}
	return &Order{
		GatewayOrderID: p.GatewayOrderID,
		AmountPaise:    p.AmountPaise,
		Currency:       "INR",
	}
}

func (s *Service) findByKey(ctx context.Context, userID int64, key string) (*Payment, error) {
	return scanPayment(s.pool.QueryRow(ctx,
		`SELECT `+paymentColumns+` FROM payments WHERE user_id = $1 AND idempotency_key = $2`,
		userID, key))
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func (s *Service) HandleWebhook(ctx context.Context, headers http.Header, body []byte) error {
	return s.handleWebhook(ctx, headers, body)
}

func (s *Service) handleWebhook(ctx context.Context, headers http.Header, body []byte) error {
	ev, err := s.gateway.VerifyWebhook(headers, body)
	if err != nil {
		return err
	}
	return s.applyEvent(ctx, ev, body)
}

// applyEvent is the single idempotent credit path. Both verified webhooks and
// the reconciliation job call it.
func (s *Service) applyEvent(ctx context.Context, ev WebhookEvent, raw []byte) error {
	return database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			INSERT INTO webhook_events (gateway, event_id, type, payload)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (gateway, event_id) DO NOTHING`,
			s.gateway.Name(), ev.EventID, ev.Type, raw)
		if err != nil {
			return fmt.Errorf("record webhook: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return nil // duplicate delivery
		}

		payment, err := scanPayment(tx.QueryRow(ctx,
			`SELECT `+paymentColumns+` FROM payments WHERE gateway_order_id = $1 FOR UPDATE`,
			ev.GatewayOrderID))
		if errors.Is(err, pgx.ErrNoRows) {
			slog.Warn("webhook for unknown order", "order", ev.GatewayOrderID, "event", ev.EventID)
			return nil
		}
		if err != nil {
			return fmt.Errorf("lock payment: %w", err)
		}

		switch ev.Type {
		case EventSucceeded:
			if payment.Status == StatusSucceeded {
				return nil
			}
			if payment.AmountPaise != ev.AmountPaise {
				return fmt.Errorf("%w: payment %d expected %d, got %d",
					ErrAmountMismatch, payment.ID, payment.AmountPaise, ev.AmountPaise)
			}
			if _, err := tx.Exec(ctx, `
				UPDATE payments SET status = $2, gateway_payment_id = $3, updated_at = now()
				WHERE id = $1`, payment.ID, StatusSucceeded, ev.GatewayPaymentID); err != nil {
				return fmt.Errorf("mark payment succeeded: %w", err)
			}
			return s.wallet.Topup(ctx, tx, payment.UserID, payment.ID, payment.AmountPaise)
		case EventFailed:
			if payment.Status == StatusSucceeded {
				return nil
			}
			_, err := tx.Exec(ctx, `
				UPDATE payments SET status = $2, updated_at = now()
				WHERE id = $1 AND status <> $3`, payment.ID, StatusFailed, StatusSucceeded)
			return err
		default:
			return fmt.Errorf("%w: unsupported event type %q", ErrInvalidEvent, ev.Type)
		}
	})
}

// ReconcilePending asks the gateway about orders that have been pending for a
// while. A gateway that supports status lookups lets this close the gap when a
// webhook is lost.
func (s *Service) ReconcilePending(ctx context.Context, olderThanMinutes int) (int, error) {
	if olderThanMinutes <= 0 {
		olderThanMinutes = 15
	}
	rows, err := s.pool.Query(ctx, `
		SELECT gateway_order_id, amount_paise
		FROM payments
		WHERE status IN ($1, $2)
		  AND gateway_order_id IS NOT NULL
		  AND created_at < now() - make_interval(mins => $3)
		ORDER BY id
		LIMIT 100`, StatusCreated, StatusPending, olderThanMinutes)
	if err != nil {
		return 0, fmt.Errorf("list pending payments: %w", err)
	}
	type pending struct {
		order  string
		amount int64
	}
	var list []pending
	for rows.Next() {
		var p pending
		if err := rows.Scan(&p.order, &p.amount); err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	updated := 0
	for _, p := range list {
		st, err := s.gateway.GetOrderStatus(ctx, p.order)
		if err != nil {
			slog.Warn("payment status lookup failed", "order", p.order, "error", err)
			continue
		}
		var eventType string
		switch st.Status {
		case StatusSucceeded:
			eventType = EventSucceeded
		case StatusFailed:
			eventType = EventFailed
		default:
			continue
		}
		ev := WebhookEvent{
			EventID:          "reconcile:" + p.order,
			Type:             eventType,
			GatewayOrderID:   p.order,
			GatewayPaymentID: st.GatewayPaymentID,
			AmountPaise:      p.amount,
		}
		raw, _ := json.Marshal(ev)
		if err := s.applyEvent(ctx, ev, raw); err != nil {
			slog.Error("reconcile payment failed", "order", p.order, "error", err)
			continue
		}
		updated++
	}
	return updated, nil
}

func (s *Service) SimulatePayment(ctx context.Context, gatewayOrderID string) (*Payment, error) {
	payment, err := scanPayment(s.pool.QueryRow(ctx,
		`SELECT `+paymentColumns+` FROM payments WHERE gateway_order_id = $1`, gatewayOrderID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrPaymentNotFound
	}
	if err != nil {
		return nil, err
	}
	if payment.Status == StatusSucceeded {
		return payment, nil
	}
	mock, ok := s.gateway.(*MockGateway)
	if !ok {
		return nil, fmt.Errorf("dev payment endpoint requires the mock gateway")
	}
	body, headers, err := mock.BuildWebhook(payment.GatewayOrderID, fmt.Sprintf("pay_%d", payment.ID), payment.AmountPaise)
	if err != nil {
		return nil, err
	}
	if err := s.handleWebhook(ctx, headers, body); err != nil {
		return nil, err
	}
	return scanPayment(s.pool.QueryRow(ctx, `SELECT `+paymentColumns+` FROM payments WHERE id = $1`, payment.ID))
}
