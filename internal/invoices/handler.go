package invoices

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/auth"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) GetForSession(c *gin.Context) {
	sessionID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || sessionID <= 0 {
		httpx.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "invalid session id")
		return
	}

	inv, err := h.svc.GetForUser(c.Request.Context(), sessionID, auth.UserID(c))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.Error(c, http.StatusNotFound, "NOT_FOUND", "invoice not found")
			return
		}
		slog.Error("get invoice failed", "error", err, "session_id", sessionID, "request_id", c.GetString("request_id"))
		httpx.Error(c, http.StatusInternalServerError, "INTERNAL", "something went wrong")
		return
	}
	c.JSON(http.StatusOK, gin.H{"invoice": inv})
}
