package payments

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
)

const (
	mockSignatureHeader = "X-Signature"
	mockCurrency        = "INR"
)

// MockGateway is a self-contained gateway for local development and tests.
// It signs webhooks with MOCK_WEBHOOK_SECRET and can be driven by the dev-only
// /dev/payments/:order_id/pay endpoint.
type MockGateway struct {
	secret string

	mu     sync.Mutex
	orders map[string]OrderStatus
}

func NewMockGateway(secret string) *MockGateway {
	return &MockGateway{secret: secret, orders: map[string]OrderStatus{}}
}

func (g *MockGateway) Name() string { return "mock" }

func (g *MockGateway) CreateOrder(_ context.Context, amountPaise int64, receipt string) (Order, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return Order{}, fmt.Errorf("generate mock order: %w", err)
	}
	order := Order{
		GatewayOrderID: "mock_order_" + hex.EncodeToString(b),
		AmountPaise:    amountPaise,
		Currency:       mockCurrency,
		CheckoutURL:    "https://mock.local/checkout/" + receipt,
	}
	g.mu.Lock()
	g.orders[order.GatewayOrderID] = OrderStatus{Status: StatusPending, AmountPaise: amountPaise}
	g.mu.Unlock()
	return order, nil
}

type mockWebhookPayload struct {
	EventID     string `json:"event_id"`
	Type        string `json:"type"`
	OrderID     string `json:"order_id"`
	PaymentID   string `json:"payment_id"`
	AmountPaise int64  `json:"amount_paise"`
	Currency    string `json:"currency"`
}

func (g *MockGateway) VerifyWebhook(headers http.Header, body []byte) (WebhookEvent, error) {
	sig := headers.Get(mockSignatureHeader)
	if sig == "" || g.secret == "" || !VerifyHMAC([]byte(g.secret), body, sig) {
		return WebhookEvent{}, ErrBadSignature
	}
	var p mockWebhookPayload
	if err := json.Unmarshal(body, &p); err != nil {
		return WebhookEvent{}, fmt.Errorf("%w: %v", ErrInvalidEvent, err)
	}
	if p.EventID == "" || p.OrderID == "" || p.AmountPaise <= 0 {
		return WebhookEvent{}, ErrInvalidEvent
	}
	if p.Type != EventSucceeded && p.Type != EventFailed {
		return WebhookEvent{}, ErrInvalidEvent
	}
	return WebhookEvent{
		EventID:          p.EventID,
		Type:             p.Type,
		GatewayOrderID:   p.OrderID,
		GatewayPaymentID: p.PaymentID,
		AmountPaise:      p.AmountPaise,
	}, nil
}

func (g *MockGateway) GetOrderStatus(_ context.Context, gatewayOrderID string) (OrderStatus, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if st, ok := g.orders[gatewayOrderID]; ok {
		return st, nil
	}
	return OrderStatus{Status: "unknown"}, nil
}

// Sign lets the development-only payer endpoint produce a valid webhook.
func (g *MockGateway) Sign(body []byte) string {
	return SignHMAC([]byte(g.secret), body)
}

func (g *MockGateway) BuildWebhook(orderID string, paymentID string, amountPaise int64) ([]byte, http.Header, error) {
	if strings.TrimSpace(orderID) == "" {
		return nil, nil, ErrInvalidEvent
	}
	p := mockWebhookPayload{
		EventID:     "evt_" + paymentID,
		Type:        EventSucceeded,
		OrderID:     orderID,
		PaymentID:   paymentID,
		AmountPaise: amountPaise,
		Currency:    mockCurrency,
	}
	body, err := json.Marshal(p)
	if err != nil {
		return nil, nil, err
	}
	h := http.Header{}
	h.Set(mockSignatureHeader, g.Sign(body))
	return body, h, nil
}
