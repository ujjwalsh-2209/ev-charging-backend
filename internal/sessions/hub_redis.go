package sessions

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const sessionChannelPrefix = "sessions:"

// RedisHub fans live updates across API instances. Each instance subscribes to
// Redis and forwards messages to its own SSE clients. When Redis is missing or
// briefly unavailable, Publish falls back to local delivery so a single
// instance still works.
type RedisHub struct {
	local *MemoryHub
	rdb   *redis.Client
}

func NewRedisHub(local *MemoryHub, rdb *redis.Client) *RedisHub {
	return &RedisHub{local: local, rdb: rdb}
}

func (h *RedisHub) Subscribe(sessionID int64) (<-chan []byte, func()) {
	return h.local.Subscribe(sessionID)
}

func (h *RedisHub) Publish(sessionID int64, data any) {
	b, err := json.Marshal(data)
	if err != nil {
		return
	}
	ctx := context.Background()
	if err := h.rdb.Publish(ctx, sessionChannelPrefix+strconv.FormatInt(sessionID, 10), b).Err(); err != nil {
		slog.Warn("redis publish failed, delivering locally", "session_id", sessionID, "error", err)
		h.local.publishBytes(sessionID, b)
	}
}

// Run subscribes to the session channel pattern and feeds this instance's
// local subscribers. It returns when ctx is cancelled.
func (h *RedisHub) Run(ctx context.Context) {
	pubsub := h.rdb.PSubscribe(ctx, sessionChannelPrefix+"*")
	defer pubsub.Close()
	// A pending receive can outlive context cancellation while the connection
	// is healthy. Closing the subscription reliably wakes it up on shutdown.
	stopClose := context.AfterFunc(ctx, func() { _ = pubsub.Close() })
	defer stopClose()

	for {
		msg, err := pubsub.ReceiveMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Warn("redis subscription error", "error", err)
			// ReceiveMessage can return immediately while Redis is down. Back off
			// instead of turning an outage into a hot error-logging loop.
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
			continue
		}
		id, ok := strings.CutPrefix(msg.Channel, sessionChannelPrefix)
		if !ok {
			continue
		}
		sessionID, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			continue
		}
		h.local.publishBytes(sessionID, []byte(msg.Payload))
	}
}
