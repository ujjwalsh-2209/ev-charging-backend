package invoices

import (
	"errors"
	"time"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/billing"
)

var ErrNotFound = errors.New("invoice not found")

type Invoice struct {
	ID            int64          `json:"id"`
	InvoiceNumber string         `json:"invoice_number"`
	SessionID     int64          `json:"session_id"`
	UserID        int64          `json:"user_id"`
	SubtotalPaise int64          `json:"subtotal_paise"`
	TaxPaise      int64          `json:"tax_paise"`
	TotalPaise    int64          `json:"total_paise"`
	LineItems     []billing.Line `json:"line_items"`
	IssuedAt      time.Time      `json:"issued_at"`
}

type CreateParams struct {
	SessionID     int64
	UserID        int64
	SubtotalPaise int64
	TaxPaise      int64
	TotalPaise    int64
	LineItems     []billing.Line
	At            time.Time
}
