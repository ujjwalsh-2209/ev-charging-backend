package invoices

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/database"
)

type Repository struct {
	db database.DBTX
}

func NewRepository(db database.DBTX) *Repository {
	return &Repository{db: db}
}

func formatNumber(year, sequence int64) string {
	return fmt.Sprintf("EV-%d-%06d", year, sequence)
}

func (r *Repository) Create(ctx context.Context, p CreateParams) (*Invoice, error) {
	lines, err := json.Marshal(p.LineItems)
	if err != nil {
		return nil, fmt.Errorf("encode invoice lines: %w", err)
	}

	var sequence int64
	if err := r.db.QueryRow(ctx, `SELECT nextval('invoice_seq')`).Scan(&sequence); err != nil {
		return nil, fmt.Errorf("next invoice sequence: %w", err)
	}

	inv := Invoice{
		InvoiceNumber: formatNumber(int64(p.At.Year()), sequence),
		SessionID:     p.SessionID,
		UserID:        p.UserID,
		SubtotalPaise: p.SubtotalPaise,
		TaxPaise:      p.TaxPaise,
		TotalPaise:    p.TotalPaise,
		LineItems:     p.LineItems,
	}
	err = r.db.QueryRow(ctx, `
		INSERT INTO invoices (invoice_number, session_id, user_id, subtotal_paise, tax_paise, total_paise, line_items, issued_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8)
		RETURNING id, issued_at`,
		inv.InvoiceNumber, p.SessionID, p.UserID,
		p.SubtotalPaise, p.TaxPaise, p.TotalPaise, string(lines),
		p.At,
	).Scan(&inv.ID, &inv.IssuedAt)
	if err != nil {
		return nil, fmt.Errorf("insert invoice: %w", err)
	}
	return &inv, nil
}

func (r *Repository) GetBySessionAndUser(ctx context.Context, sessionID, userID int64) (*Invoice, error) {
	var (
		inv   Invoice
		lines []byte
	)
	err := r.db.QueryRow(ctx, `
		SELECT id, invoice_number, session_id, user_id, subtotal_paise, tax_paise,
		       total_paise, line_items, issued_at
		FROM invoices
		WHERE session_id = $1 AND user_id = $2`, sessionID, userID,
	).Scan(
		&inv.ID, &inv.InvoiceNumber, &inv.SessionID, &inv.UserID,
		&inv.SubtotalPaise, &inv.TaxPaise, &inv.TotalPaise,
		&lines, &inv.IssuedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get invoice: %w", err)
	}
	if err := json.Unmarshal(lines, &inv.LineItems); err != nil {
		return nil, fmt.Errorf("decode invoice lines: %w", err)
	}
	return &inv, nil
}
