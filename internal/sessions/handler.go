package sessions

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/auth"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/httpx"
)

const maxIdempotencyKeyLength = 128

type ServiceAPI interface {
	Start(ctx context.Context, userID, connectorID int64, idempotencyKey string) (*Session, error)
	Stop(ctx context.Context, userID, sessionID int64) (*Session, error)
	Get(ctx context.Context, userID, sessionID int64) (*Session, error)
	List(ctx context.Context, userID int64, limit int) ([]Session, error)
}

type Handler struct {
	svc ServiceAPI
}

func NewHandler(svc ServiceAPI) *Handler {
	return &Handler{svc: svc}
}

type startRequest struct {
	ConnectorID int64 `json:"connector_id" binding:"required,gt=0"`
}

func (h *Handler) Start(c *gin.Context) {
	key := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if key == "" || len(key) > maxIdempotencyKeyLength {
		httpx.Error(c, http.StatusBadRequest, "IDEMPOTENCY_KEY_REQUIRED",
			"provide an Idempotency-Key header of at most 128 characters")
		return
	}

	var req startRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body")
		return
	}

	session, err := h.svc.Start(c.Request.Context(), auth.UserID(c), req.ConnectorID, key)
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"session": session})
}

func (h *Handler) Stop(c *gin.Context) {
	sessionID, ok := sessionIDParam(c)
	if !ok {
		return
	}
	session, err := h.svc.Stop(c.Request.Context(), auth.UserID(c), sessionID)
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"session": session})
}

func (h *Handler) Get(c *gin.Context) {
	sessionID, ok := sessionIDParam(c)
	if !ok {
		return
	}
	session, err := h.svc.Get(c.Request.Context(), auth.UserID(c), sessionID)
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"session": session})
}

func (h *Handler) List(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	list, err := h.svc.List(c.Request.Context(), auth.UserID(c), limit)
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"sessions": list})
}

func sessionIDParam(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "invalid session id")
		return 0, false
	}
	return id, true
}

func (h *Handler) writeError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrIdempotencyKeyRequired):
		httpx.Error(c, http.StatusBadRequest, "IDEMPOTENCY_KEY_REQUIRED",
			"provide an Idempotency-Key header of at most 128 characters")
	case errors.Is(err, ErrConnectorNotFound), errors.Is(err, ErrNotFound):
		httpx.Error(c, http.StatusNotFound, "NOT_FOUND", "not found")
	case errors.Is(err, ErrConnectorBusy):
		httpx.Error(c, http.StatusConflict, "CONNECTOR_BUSY", "another session is already using this connector")
	case errors.Is(err, ErrConnectorUnavailable):
		httpx.Error(c, http.StatusConflict, "CONNECTOR_UNAVAILABLE", "this connector is not available for charging")
	case errors.Is(err, ErrInvalidState):
		httpx.Error(c, http.StatusConflict, "INVALID_STATE", "this action is not allowed in the session's current state")
	case errors.Is(err, ErrInsufficientBalance):
		httpx.Error(c, http.StatusUnprocessableEntity, "INSUFFICIENT_BALANCE", "wallet balance is too low to start charging")
	case errors.Is(err, ErrProviderFailed):
		httpx.Error(c, http.StatusBadGateway, "PROVIDER_FAILED", "the charger did not accept the command")
	default:
		slog.Error("session request failed", "error", err, "request_id", c.GetString("request_id"))
		httpx.Error(c, http.StatusInternalServerError, "INTERNAL", "something went wrong")
	}
}
