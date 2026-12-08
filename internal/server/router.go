package server

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/auth"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/chargers"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/config"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/httpx"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/invoices"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/sessions"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/stations"
)

func NewRouter(
	cfg *config.Config,
	db *pgxpool.Pool,
	chargerSvc *chargers.Service,
	sessionHandler *sessions.Handler,
	invoiceHandler *invoices.Handler,
) *gin.Engine {
	if cfg.Env == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(httpx.RequestID(), gin.Logger(), gin.Recovery())

	r.GET("/health", healthHandler(db))

	tokens := auth.NewTokenManager(cfg.JWTSecret, cfg.JWTTTL)
	authHandler := auth.NewHandler(auth.NewService(auth.NewRepository(db), tokens))
	stationHandler := stations.NewHandler(stations.NewService(stations.NewRepository(db)))
	chargerHandler := chargers.NewHandler(chargerSvc)

	v1 := r.Group("/api/v1")
	v1.POST("/auth/signup", authHandler.Signup)
	v1.POST("/auth/login", authHandler.Login)
	v1.GET("/stations", stationHandler.Search)
	v1.GET("/stations/:id", stationHandler.Get)
	v1.GET("/chargers/:id", chargerHandler.Get)

	protected := v1.Group("")
	protected.Use(auth.RequireAuth(tokens))
	protected.GET("/me", authHandler.Me)

	protected.POST("/sessions/start", sessionHandler.Start)
	protected.POST("/sessions/:id/stop", sessionHandler.Stop)
	protected.GET("/sessions", sessionHandler.List)
	protected.GET("/sessions/:id", sessionHandler.Get)
	protected.GET("/sessions/:id/invoice", invoiceHandler.GetForSession)

	return r
}

func healthHandler(db *pgxpool.Pool) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unhealthy", "database": "down"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok", "database": "up"})
	}
}
