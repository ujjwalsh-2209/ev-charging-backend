package payments

import (
	"context"
	"errors"
	"net/http"
	"time"
)

var (
	ErrBadSignature    = errors.New("invalid webhook signature")
	ErrInvalidEvent    = errors.New("invalid webhook event")
	ErrPaymentNotFound = errors.New("payment not found")
	ErrInvalidAmount   = errors.New("amount is outside the allowed range")
	ErrAmountMismatch  = errors.New("webhook amount does not match the order")
	ErrGateway         = errors.New("payment gateway failed")
)

const (
	StatusCreated   = "created"
	StatusPending   = "pending"
	StatusSucceeded = "succeeded"
	StatusFailed    = "failed"
	StatusRefunded  = "refunded"

	EventSucceeded = "payment.succeeded"
	EventFailed    = "payment.failed"
)

type Order struct {
	GatewayOrderID string `json:"gateway_order_id"`
	AmountPaise    int64  `json:"amount_paise"`
	Currency       string `json:"currency"`
	CheckoutURL    string `json:"checkout_url,omitempty"`
}

type WebhookEvent struct {
	EventID          string
	Type             string
	GatewayOrderID   string
	GatewayPaymentID string
	AmountPaise      int64
}

type OrderStatus struct {
	Status           string
	GatewayPaymentID string
	AmountPaise      int64
}

type Gateway interface {
	Name() string
	CreateOrder(ctx context.Context, amountPaise int64, receipt string) (Order, error)
	VerifyWebhook(headers http.Header, body []byte) (WebhookEvent, error)
	GetOrderStatus(ctx context.Context, gatewayOrderID string) (OrderStatus, error)
}

type Payment struct {
	ID               int64     `json:"id"`
	UserID           int64     `json:"user_id"`
	Gateway          string    `json:"gateway"`
	GatewayOrderID   string    `json:"gateway_order_id,omitempty"`
	GatewayPaymentID string    `json:"gateway_payment_id,omitempty"`
	AmountPaise      int64     `json:"amount_paise"`
	Status           string    `json:"status"`
	Method           string    `json:"method"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}
