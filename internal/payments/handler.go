package payments

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/auth"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/httpx"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/metrics"
)

const maxWebhookBytes = 1 << 20 // 1 MiB

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

type topUpRequest struct {
	AmountPaise int64 `json:"amount_paise" binding:"required,gt=0"`
}

func (h *Handler) TopUp(c *gin.Context) {
	key := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if key == "" || len(key) > 128 {
		httpx.Error(c, http.StatusBadRequest, "IDEMPOTENCY_KEY_REQUIRED",
			"provide an Idempotency-Key header of at most 128 characters")
		return
	}
	var req topUpRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body")
		return
	}

	payment, order, err := h.svc.CreateTopUp(c.Request.Context(), auth.UserID(c), req.AmountPaise, key)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidAmount):
			httpx.Error(c, http.StatusBadRequest, "INVALID_AMOUNT", "amount must be between 1000 and 5000000 paise")
		case errors.Is(err, ErrGateway):
			httpx.Error(c, http.StatusBadGateway, "GATEWAY_FAILED", "the payment gateway did not accept the order")
		default:
			slog.Error("create top-up failed", "error", err, "request_id", c.GetString("request_id"))
			httpx.Error(c, http.StatusInternalServerError, "INTERNAL", "something went wrong")
		}
		return
	}

	body := gin.H{"payment": payment}
	if order != nil {
		body["order"] = order
	}
	c.JSON(http.StatusCreated, body)
}

func (h *Handler) Webhook(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxWebhookBytes)
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		httpx.Error(c, http.StatusBadRequest, "INVALID_BODY", "could not read webhook body")
		return
	}

	if err := h.svc.HandleWebhook(c.Request.Context(), c.Request.Header, body); err != nil {
		switch {
		case errors.Is(err, ErrBadSignature):
			metrics.WebhooksReceived.WithLabelValues("bad_signature").Inc()
			httpx.Error(c, http.StatusUnauthorized, "INVALID_SIGNATURE", "webhook signature is invalid")
		case errors.Is(err, ErrInvalidEvent):
			metrics.WebhooksReceived.WithLabelValues("invalid_event").Inc()
			httpx.Error(c, http.StatusBadRequest, "INVALID_EVENT", "webhook event is invalid")
		case errors.Is(err, ErrAmountMismatch):
			metrics.WebhooksReceived.WithLabelValues("amount_mismatch").Inc()
			httpx.Error(c, http.StatusBadRequest, "AMOUNT_MISMATCH", "webhook amount does not match the order")
		default:
			// Return 500 so the gateway retries a transient failure.
			metrics.WebhooksReceived.WithLabelValues("error").Inc()
			slog.Error("payment webhook failed", "error", err, "request_id", c.GetString("request_id"))
			httpx.Error(c, http.StatusInternalServerError, "INTERNAL", "could not process webhook")
		}
		return
	}
	metrics.WebhooksReceived.WithLabelValues("ok").Inc()
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// DevPay is registered only in development. It plays the part of the user
// completing the mock gateway's checkout page.
func (h *Handler) DevPay(c *gin.Context) {
	orderID := strings.TrimSpace(c.Param("order_id"))
	if orderID == "" {
		httpx.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "order id is required")
		return
	}
	payment, err := h.svc.SimulatePayment(c.Request.Context(), orderID)
	if err != nil {
		if errors.Is(err, ErrPaymentNotFound) {
			httpx.Error(c, http.StatusNotFound, "NOT_FOUND", "payment order not found")
			return
		}
		slog.Error("dev payment failed", "error", err, "order", orderID, "request_id", c.GetString("request_id"))
		httpx.Error(c, http.StatusInternalServerError, "INTERNAL", "could not complete payment")
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "paid", "payment": payment})
}
