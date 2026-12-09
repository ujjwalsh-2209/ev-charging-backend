// Package wallet implements the append-only wallet ledger.
//
// Rules:
//
//	entry          balance   held
//	topup          +amount   none
//	hold           none      +amount   (requires balance-held >= amount)
//	capture        -final    -hold
//	hold_release   none      -hold
//	refund         +amount   none
//
// A row is never edited. Mistakes are corrected with a reversing row. Every
// change locks the wallet row and writes a ledger row with a unique
// idempotency key, so retries cannot double-credit or double-hold.
package wallet

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

type entry struct {
	Type      string
	Amount    int64
	DBalance  int64
	DHeld     int64
	SessionID *int64
	PaymentID *int64
	Key       string
}

// apply must be called inside a transaction. It reports whether anything changed.
func (s *Service) apply(ctx context.Context, tx pgx.Tx, userID int64, e entry) (bool, error) {
	if e.Amount <= 0 {
		return false, ErrInvalidAmount
	}
	if _, err := tx.Exec(ctx, `INSERT INTO wallets (user_id) VALUES ($1) ON CONFLICT (user_id) DO NOTHING`, userID); err != nil {
		return false, fmt.Errorf("ensure wallet: %w", err)
	}

	var walletID, balance, held int64
	if err := tx.QueryRow(ctx,
		`SELECT id, balance_paise, held_paise FROM wallets WHERE user_id = $1 FOR UPDATE`, userID).
		Scan(&walletID, &balance, &held); err != nil {
		return false, fmt.Errorf("lock wallet: %w", err)
	}

	// The wallet row lock makes this check race-free for the same wallet.
	var exists bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM wallet_ledger WHERE idempotency_key = $1)`, e.Key).Scan(&exists); err != nil {
		return false, fmt.Errorf("check idempotency key: %w", err)
	}
	if exists {
		return false, nil
	}

	newBalance, newHeld := balance+e.DBalance, held+e.DHeld
	if newBalance < 0 || newHeld < 0 || newHeld > newBalance {
		return false, ErrInsufficientBalance
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO wallet_ledger
		  (wallet_id, entry_type, amount_paise, balance_after_paise, held_after_paise, session_id, payment_id, idempotency_key)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		walletID, e.Type, e.Amount, newBalance, newHeld, e.SessionID, e.PaymentID, e.Key); err != nil {
		return false, fmt.Errorf("insert ledger: %w", err)
	}
	if _, err := tx.Exec(ctx,
		`UPDATE wallets SET balance_paise = $2, held_paise = $3, updated_at = now() WHERE id = $1`,
		walletID, newBalance, newHeld); err != nil {
		return false, fmt.Errorf("update wallet: %w", err)
	}
	return true, nil
}

func (s *Service) Topup(ctx context.Context, tx pgx.Tx, userID, paymentID, amount int64) error {
	_, err := s.apply(ctx, tx, userID, entry{
		Type: "topup", Amount: amount, DBalance: amount, PaymentID: &paymentID,
		Key: fmt.Sprintf("topup:payment:%d", paymentID),
	})
	return err
}

func (s *Service) Hold(ctx context.Context, tx pgx.Tx, userID, sessionID, amount int64) error {
	_, err := s.apply(ctx, tx, userID, entry{
		Type: "hold", Amount: amount, DHeld: amount, SessionID: &sessionID,
		Key: fmt.Sprintf("hold:session:%d", sessionID),
	})
	return err
}

// Capture takes the final charge from the balance and frees the whole hold.
// final is capped at hold; a zero final charge is a release.
func (s *Service) Capture(ctx context.Context, tx pgx.Tx, userID, sessionID, hold, final int64) error {
	if hold <= 0 {
		return nil
	}
	if final < 0 {
		final = 0
	}
	if final > hold {
		final = hold
	}
	if final == 0 {
		return s.Release(ctx, tx, userID, sessionID, hold)
	}
	_, err := s.apply(ctx, tx, userID, entry{
		Type: "capture", Amount: final, DBalance: -final, DHeld: -hold, SessionID: &sessionID,
		Key: fmt.Sprintf("capture:session:%d", sessionID),
	})
	return err
}

func (s *Service) Release(ctx context.Context, tx pgx.Tx, userID, sessionID, hold int64) error {
	if hold <= 0 {
		return nil
	}
	_, err := s.apply(ctx, tx, userID, entry{
		Type: "hold_release", Amount: hold, DHeld: -hold, SessionID: &sessionID,
		Key: fmt.Sprintf("release:session:%d", sessionID),
	})
	return err
}

// Refund credits money back. It is used by admin tooling and gateway refunds.
func (s *Service) Refund(ctx context.Context, tx pgx.Tx, userID, paymentID, amount int64) error {
	_, err := s.apply(ctx, tx, userID, entry{
		Type: "refund", Amount: amount, DBalance: amount, PaymentID: &paymentID,
		Key: fmt.Sprintf("refund:payment:%d", paymentID),
	})
	return err
}

func (s *Service) Get(ctx context.Context, userID int64) (*Wallet, error) {
	if _, err := s.pool.Exec(ctx, `INSERT INTO wallets (user_id) VALUES ($1) ON CONFLICT (user_id) DO NOTHING`, userID); err != nil {
		return nil, fmt.Errorf("ensure wallet: %w", err)
	}
	var w Wallet
	if err := s.pool.QueryRow(ctx,
		`SELECT balance_paise, held_paise, updated_at FROM wallets WHERE user_id = $1`, userID).
		Scan(&w.BalancePaise, &w.HeldPaise, &w.UpdatedAt); err != nil {
		return nil, fmt.Errorf("get wallet: %w", err)
	}
	w.AvailablePaise = w.BalancePaise - w.HeldPaise
	return &w, nil
}

func (s *Service) List(ctx context.Context, userID int64, limit int, beforeID int64) ([]LedgerEntry, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT l.id, l.entry_type, l.amount_paise, l.balance_after_paise, l.held_after_paise,
		       l.session_id, l.payment_id, l.created_at
		FROM wallet_ledger l
		JOIN wallets w ON w.id = l.wallet_id
		WHERE w.user_id = $1 AND ($2 = 0 OR l.id < $2)
		ORDER BY l.id DESC
		LIMIT $3`, userID, beforeID, limit)
	if err != nil {
		return nil, fmt.Errorf("list ledger: %w", err)
	}
	defer rows.Close()

	out := []LedgerEntry{}
	for rows.Next() {
		var e LedgerEntry
		if err := rows.Scan(&e.ID, &e.EntryType, &e.AmountPaise, &e.BalanceAfterPaise, &e.HeldAfterPaise,
			&e.SessionID, &e.PaymentID, &e.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan ledger: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// CheckIntegrity returns wallets whose materialised balance differs from the
// sum of their ledger. Any result is a bug.
func (s *Service) CheckIntegrity(ctx context.Context) ([]Mismatch, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT w.id, w.user_id, w.balance_paise, COALESCE(SUM(CASE l.entry_type
			WHEN 'topup' THEN l.amount_paise
			WHEN 'refund' THEN l.amount_paise
			WHEN 'capture' THEN -l.amount_paise
			WHEN 'adjustment' THEN l.amount_paise
			ELSE 0 END), 0) AS ledger_balance
		FROM wallets w
		LEFT JOIN wallet_ledger l ON l.wallet_id = w.id
		GROUP BY w.id, w.user_id, w.balance_paise
		HAVING w.balance_paise <> COALESCE(SUM(CASE l.entry_type
			WHEN 'topup' THEN l.amount_paise
			WHEN 'refund' THEN l.amount_paise
			WHEN 'capture' THEN -l.amount_paise
			WHEN 'adjustment' THEN l.amount_paise
			ELSE 0 END), 0)`)
	if err != nil {
		return nil, fmt.Errorf("check ledger integrity: %w", err)
	}
	defer rows.Close()

	out := []Mismatch{}
	for rows.Next() {
		var m Mismatch
		if err := rows.Scan(&m.WalletID, &m.UserID, &m.BalancePaise, &m.LedgerBalance); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
