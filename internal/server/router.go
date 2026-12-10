package server

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/auth"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/chargers"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/config"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/httpx"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/invoices"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/metrics"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/payments"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/sessions"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/stations"
	"github.com/ujjwalsh-2209/ev-charging-backend/internal/wallet"
)

// Deps is everything the HTTP layer needs. Keeping it explicit makes the
// wiring in cmd/api visible and lets tests build a router with fakes.
type Deps struct {
	Config   *config.Config
	DB       *pgxpool.Pool
	Redis    *redis.Client
	Chargers *chargers.Service
	Sessions *sessions.Handler
	Invoices *invoices.Handler
	Wallet   *wallet.Handler
	Payments *payments.Handler
}

func NewRouter(d Deps) *gin.Engine {
	if d.Config.Env == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	if len(d.Config.TrustedProxies) == 0 {
		_ = r.SetTrustedProxies(nil)
	} else {
		_ = r.SetTrustedProxies(d.Config.TrustedProxies)
	}
	r.Use(httpx.RequestID(), httpx.SecurityHeaders(d.Config.Env == "production"),
		httpx.MaxBodyBytes(1<<20), metrics.Middleware(), gin.Logger(), gin.Recovery())

	r.GET("/health", healthHandler())
	r.GET("/ready", readinessHandler(d.DB, d.Redis))
	r.GET("/metrics", gin.WrapH(promhttp.Handler()))

	tokens := auth.NewTokenManager(d.Config.JWTSecret, d.Config.JWTTTL)
	authHandler := auth.NewHandler(auth.NewService(auth.NewRepository(d.DB), tokens))
	stationHandler := stations.NewHandler(stations.NewService(stations.NewRepository(d.DB)))
	chargerHandler := chargers.NewHandler(d.Chargers)

	v1 := r.Group("/api/v1")

	authLimit := httpx.RateLimit(d.Redis, 10, time.Minute, httpx.LimitByIP)
	v1.POST("/auth/signup", authLimit, authHandler.Signup)
	v1.POST("/auth/login", authLimit, authHandler.Login)

	v1.GET("/stations", stationHandler.Search)
	v1.GET("/stations/:id", stationHandler.Get)
	v1.GET("/chargers/:id", chargerHandler.Get)

	// Gateways call this directly; authenticity comes from the signature over
	// the raw body, not from a JWT.
	v1.POST("/payments/webhook", d.Payments.Webhook)

	protected := v1.Group("")
	protected.Use(auth.RequireAuth(tokens))
	protected.Use(httpx.RateLimit(d.Redis, 120, time.Minute, httpx.LimitByUser))

	protected.GET("/me", authHandler.Me)
	protected.PATCH("/me", authHandler.UpdateProfile)

	protected.POST("/sessions/start", d.Sessions.Start)
	protected.POST("/sessions/:id/stop", d.Sessions.Stop)
	protected.GET("/sessions", d.Sessions.List)
	protected.GET("/sessions/:id", d.Sessions.Get)
	protected.GET("/sessions/:id/stream", d.Sessions.Stream)
	protected.GET("/sessions/:id/invoice", d.Invoices.GetForSession)

	protected.GET("/wallet", d.Wallet.Get)
	protected.GET("/wallet/transactions", d.Wallet.List)
	protected.POST("/wallet/topup", d.Payments.TopUp)

	if d.Config.Env == "development" {
		v1.POST("/dev/payments/:order_id/pay", d.Payments.DevPay)
	}

	return r
}

// healthHandler reports only that the process is alive. Readiness, below, is
// for load balancers and checks downstream dependencies.
func healthHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	}
}

func readinessHandler(db *pgxpool.Pool, rdb *redis.Client) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()

		checks := gin.H{"database": "up"}
		ready := true
		if err := db.Ping(ctx); err != nil {
			checks["database"] = "down"
			ready = false
		}
		if rdb != nil {
			checks["redis"] = "up"
			if err := rdb.Ping(ctx).Err(); err != nil {
				checks["redis"] = "down"
				ready = false
			}
		} else {
			checks["redis"] = "not_configured"
		}
		if !ready {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "not_ready", "checks": checks})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ready", "checks": checks})
	}
}
