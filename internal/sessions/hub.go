package sessions

import (
	"encoding/json"
	"sync"
)

// Hub fans session updates out to SSE subscribers. MemoryHub is correct for a
// single API instance; RedisHub is used when REDIS_ADDR is configured.
type Hub interface {
	Publish(sessionID int64, update any)
	Subscribe(sessionID int64) (<-chan []byte, func())
}

type MemoryHub struct {
	mu   sync.RWMutex
	subs map[int64]map[chan []byte]struct{}
}

func NewMemoryHub() *MemoryHub {
	return &MemoryHub{subs: map[int64]map[chan []byte]struct{}{}}
}

func (h *MemoryHub) Subscribe(sessionID int64) (<-chan []byte, func()) {
	ch := make(chan []byte, 16)
	h.mu.Lock()
	if h.subs[sessionID] == nil {
		h.subs[sessionID] = map[chan []byte]struct{}{}
	}
	h.subs[sessionID][ch] = struct{}{}
	h.mu.Unlock()

	cancel := func() {
		h.mu.Lock()
		if set, ok := h.subs[sessionID]; ok {
			if _, exists := set[ch]; exists {
				delete(set, ch)
				close(ch)
			}
			if len(set) == 0 {
				delete(h.subs, sessionID)
			}
		}
		h.mu.Unlock()
	}
	return ch, cancel
}

func (h *MemoryHub) Publish(sessionID int64, data any) {
	b, err := json.Marshal(data)
	if err != nil {
		return
	}
	h.publishBytes(sessionID, b)
}

func (h *MemoryHub) publishBytes(sessionID int64, b []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for ch := range h.subs[sessionID] {
		select {
		case ch <- b:
		default: // slow client: drop this update, the next one replaces it
		}
	}
}
