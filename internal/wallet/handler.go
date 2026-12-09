package wallet

import (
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

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Get(c *gin.Context) {
	w, err := h.svc.Get(c.Request.Context(), auth.UserID(c))
	if err != nil {
		slog.Error("get wallet failed", "error", err, "request_id", c.GetString("request_id"))
		httpx.Error(c, http.StatusInternalServerError, "INTERNAL", "something went wrong")
		return
	}
	c.JSON(http.StatusOK, gin.H{"wallet": w})
}

func (h *Handler) List(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	beforeID, _ := strconv.ParseInt(c.DefaultQuery("before_id", "0"), 10, 64)
	if beforeID < 0 {
		beforeID = 0
	}
	entries, err := h.svc.List(c.Request.Context(), auth.UserID(c), limit, beforeID)
	if err != nil {
		slog.Error("list wallet ledger failed", "error", err, "request_id", c.GetString("request_id"))
		httpx.Error(c, http.StatusInternalServerError, "INTERNAL", "something went wrong")
		return
	}
	c.JSON(http.StatusOK, gin.H{"transactions": entries})
}
