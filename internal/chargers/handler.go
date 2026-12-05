package chargers

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Get(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "invalid charger id")
		return
	}
	ch, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, ErrChargerNotFound) {
			httpx.Error(c, http.StatusNotFound, "NOT_FOUND", "charger not found")
			return
		}
		slog.Error("get charger failed", "error", err, "charger_id", id, "request_id", c.GetString("request_id"))
		httpx.Error(c, http.StatusInternalServerError, "INTERNAL", "something went wrong")
		return
	}
	c.JSON(http.StatusOK, gin.H{"charger": ch})
}
