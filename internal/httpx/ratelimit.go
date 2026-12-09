package httpx

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

// RateLimit is a fixed-window counter. It uses Redis when available and an
// in-process map otherwise. It fails open: if the counter backend errors, the
// request is allowed rather than turning a cache outage into an API outage.
func RateLimit(rdb *redis.Client, limit int64, window time.Duration, keyFn func(*gin.Context) string) gin.HandlerFunc {
	if limit <= 0 || window <= 0 {
		return func(c *gin.Context) { c.Next() }
	}
	mem := &memoryCounter{m: map[string]memoryEntry{}}

	return func(c *gin.Context) {
		bucket := time.Now().Unix() / int64(window.Seconds())
		key := fmt.Sprintf("rl:%s:%d", keyFn(c), bucket)

		var n int64
		var err error
		if rdb != nil {
			ctx, cancel := context.WithTimeout(c.Request.Context(), 500*time.Millisecond)
			n, err = rdb.Incr(ctx, key).Result()
			if err == nil && n == 1 {
				rdb.Expire(ctx, key, window)
			}
			cancel()
		} else {
			n, err = mem.incr(key, window)
		}
		if err != nil {
			c.Next()
			return
		}
		if n > limit {
			c.Header("Retry-After", strconv.Itoa(int(window.Seconds())))
			Error(c, http.StatusTooManyRequests, "RATE_LIMITED", "too many requests, slow down")
			return
		}
		c.Next()
	}
}

// LimitByIP keys a limiter by client address. Use it on unauthenticated routes.
func LimitByIP(c *gin.Context) string {
	return "ip:" + c.ClientIP()
}

// LimitByUser keys a limiter by the authenticated user, falling back to the
// client address when the middleware runs before authentication.
func LimitByUser(c *gin.Context) string {
	if id, ok := c.Get("userID"); ok {
		return fmt.Sprintf("user:%v", id)
	}
	return "ip:" + c.ClientIP()
}

type memoryEntry struct {
	count  int64
	expiry time.Time
}

type memoryCounter struct {
	mu sync.Mutex
	m  map[string]memoryEntry
}

func (m *memoryCounter) incr(key string, window time.Duration) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	if len(m.m) > 10000 { // crude bound so a long-running process cannot leak
		for k, e := range m.m {
			if now.After(e.expiry) {
				delete(m.m, k)
			}
		}
	}
	e := m.m[key]
	if now.After(e.expiry) {
		e = memoryEntry{expiry: now.Add(window)}
	}
	e.count++
	m.m[key] = e
	return e.count, nil
}
