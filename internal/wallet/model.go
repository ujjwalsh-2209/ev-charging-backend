package wallet

import (
	"errors"
	"time"
)

var (
	ErrInsufficientBalance = errors.New("insufficient wallet balance")
	ErrInvalidAmount       = errors.New("amount must be positive")
)

// Wallet is the materialised view of the append-only ledger.
type Wallet struct {
	BalancePaise   int64     `json:"balance_paise"`
	HeldPaise      int64     `json:"held_paise"`
	AvailablePaise int64     `json:"available_paise"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type LedgerEntry struct {
	ID                int64     `json:"id"`
	EntryType         string    `json:"entry_type"`
	AmountPaise       int64     `json:"amount_paise"`
	BalanceAfterPaise int64     `json:"balance_after_paise"`
	HeldAfterPaise    int64     `json:"held_after_paise"`
	SessionID         *int64    `json:"session_id,omitempty"`
	PaymentID         *int64    `json:"payment_id,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
}

type Mismatch struct {
	WalletID      int64 `json:"wallet_id"`
	UserID        int64 `json:"user_id"`
	BalancePaise  int64 `json:"balance_paise"`
	LedgerBalance int64 `json:"ledger_balance_paise"`
}
