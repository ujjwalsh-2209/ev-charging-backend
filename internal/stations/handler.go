package stations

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

type searchQuery struct {
	Lat           *float64 `form:"lat" binding:"required,gte=-90,lte=90"`
	Lng           *float64 `form:"lng" binding:"required,gte=-180,lte=180"`
	RadiusKm      *float64 `form:"radius_km" binding:"omitempty,gt=0,lte=100"`
	ConnectorType string   `form:"connector_type" binding:"omitempty,oneof=CCS2 TYPE2 CHADEMO GBT TYPE1"`
	VehicleClass  string   `form:"vehicle_class" binding:"omitempty,oneof=car two_three_wheeler"`
	Limit         int      `form:"limit" binding:"omitempty,min=1,max=50"`
}

func (h *Handler) Search(c *gin.Context) {
	var q searchQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		httpx.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "invalid search parameters")
		return
	}
	p := SearchParams{
		Lat:           *q.Lat,
		Lng:           *q.Lng,
		ConnectorType: q.ConnectorType,
		VehicleClass:  q.VehicleClass,
		Limit:         q.Limit,
	}
	if q.RadiusKm != nil {
		p.RadiusKm = *q.RadiusKm
	}

	list, err := h.svc.Search(c.Request.Context(), p)
	if err != nil {
		slog.Error("station search failed", "error", err, "request_id", c.GetString("request_id"))
		httpx.Error(c, http.StatusInternalServerError, "INTERNAL", "something went wrong")
		return
	}
	c.JSON(http.StatusOK, gin.H{"stations": list})
}

func (h *Handler) Get(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "invalid station id")
		return
	}
	st, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.Error(c, http.StatusNotFound, "NOT_FOUND", "station not found")
			return
		}
		slog.Error("get station failed", "error", err, "station_id", id, "request_id", c.GetString("request_id"))
		httpx.Error(c, http.StatusInternalServerError, "INTERNAL", "something went wrong")
		return
	}
	c.JSON(http.StatusOK, gin.H{"station": st})
}
