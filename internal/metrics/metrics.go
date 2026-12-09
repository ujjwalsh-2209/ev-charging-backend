// Package metrics holds the Prometheus collectors exposed at /metrics.
package metrics

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	HTTPRequests = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "http_requests_total",
		Help: "HTTP requests by method, route and status.",
	}, []string{"method", "route", "status"})

	HTTPDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "http_request_duration_seconds",
		Help:    "HTTP request latency.",
		Buckets: prometheus.DefBuckets,
	}, []string{"method", "route"})

	SessionsStarted = promauto.NewCounter(prometheus.CounterOpts{
		Name: "sessions_started_total",
		Help: "Charging sessions created successfully.",
	})
	SessionsFailed = promauto.NewCounter(prometheus.CounterOpts{
		Name: "sessions_failed_total",
		Help: "Charging sessions that failed to start.",
	})
	SessionsCompleted = promauto.NewCounter(prometheus.CounterOpts{
		Name: "sessions_completed_total",
		Help: "Charging sessions completed and invoiced.",
	})
	WebhooksReceived = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "webhooks_received_total",
		Help: "Payment webhooks by result.",
	}, []string{"result"})
	LedgerMismatch = promauto.NewCounter(prometheus.CounterOpts{
		Name: "ledger_mismatch_total",
		Help: "Wallet rows whose balance does not match the ledger.",
	})
	ChargersConnected = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "chargers_connected",
		Help: "Chargers currently connected to the OCPP gateway.",
	})
)

// Middleware records request count and latency using the matched route rather
// than the raw URL, so label cardinality stays bounded.
func Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		HTTPRequests.WithLabelValues(c.Request.Method, route, strconv.Itoa(c.Writer.Status())).Inc()
		HTTPDuration.WithLabelValues(c.Request.Method, route).Observe(time.Since(start).Seconds())
	}
}
