package sessions

import (
	"errors"
	"time"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/billing"
)

var (
	ErrNotFound               = errors.New("session not found")
	ErrConnectorNotFound      = errors.New("connector not found")
	ErrConnectorBusy          = errors.New("connector already in use")
	ErrConnectorUnavailable   = errors.New("connector not available for charging")
	ErrInsufficientBalance    = errors.New("insufficient wallet balance")
	ErrInvalidState           = errors.New("operation not allowed in this session state")
	ErrProviderFailed         = errors.New("charger did not accept the command")
	ErrIdempotencyKeyRequired = errors.New("Idempotency-Key header is required")
)

type Session struct {
	ID               int64          `json:"id"`
	UserID           int64          `json:"user_id"`
	ConnectorID      int64          `json:"connector_id"`
	Status           Status         `json:"status"`
	IDTag            string         `json:"id_tag"`
	StartMeterWh     *int64         `json:"start_meter_wh,omitempty"`
	StopMeterWh      *int64         `json:"stop_meter_wh,omitempty"`
	EnergyWh         int64          `json:"energy_wh"`
	Tariff           billing.Tariff `json:"tariff_snapshot"`
	HoldAmountPaise  int64          `json:"hold_amount_paise"`
	AmountPaise      int64          `json:"amount_paise"`
	CurrentCostPaise int64          `json:"current_cost_paise"`
	StartedAt        *time.Time     `json:"started_at,omitempty"`
	EndedAt          *time.Time     `json:"ended_at,omitempty"`
	StopReason       string         `json:"stop_reason"`
	FailureReason    string         `json:"failure_reason"`
	CreatedAt        time.Time      `json:"created_at"`

	// Joined from connectors/chargers and used internally.
	ChargerExternalID string `json:"-"`
	ConnectorNumber   int    `json:"-"`
}

type ConnectorInfo struct {
	ChargerID         int64
	ChargerStatus     string
	ChargerExternalID string
	StationID         int64
	ConnectorNumber   int
	ConnectorStatus   string
}

type CreateParams struct {
	UserID          int64
	ConnectorID     int64
	IDTag           string
	IdempotencyKey  string
	Tariff          billing.Tariff
	HoldAmountPaise int64
}

// Update is the live payload a Hub can push to clients in stage 7.
type Update struct {
	SessionID int64     `json:"session_id"`
	Status    Status    `json:"status"`
	EnergyWh  int64     `json:"energy_wh"`
	PowerW    int64     `json:"power_w"`
	CostPaise int64     `json:"cost_paise"`
	At        time.Time `json:"at"`
}
