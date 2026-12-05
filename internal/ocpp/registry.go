package ocpp

import "sync"

type Registry struct {
	mu        sync.RWMutex
	connected map[string]struct{}
}

func NewRegistry() *Registry {
	return &Registry{connected: map[string]struct{}{}}
}

func (r *Registry) Add(id string) {
	r.mu.Lock()
	r.connected[id] = struct{}{}
	r.mu.Unlock()
}

func (r *Registry) Remove(id string) {
	r.mu.Lock()
	delete(r.connected, id)
	r.mu.Unlock()
}

func (r *Registry) Has(id string) bool {
	r.mu.RLock()
	_, ok := r.connected[id]
	r.mu.RUnlock()
	return ok
}

func (r *Registry) Count() int {
	r.mu.RLock()
	n := len(r.connected)
	r.mu.RUnlock()
	return n
}
