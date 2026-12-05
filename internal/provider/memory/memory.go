package memory

import (
	"context"
	"sync"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/provider"
)

// Provider is an in-process ChargerProvider for unit tests and early local development.
type Provider struct {
	mu       sync.Mutex
	Started  []provider.StartRequest
	Stopped  []provider.StopRequest
	StartErr error
	StopErr  error
}

func New() *Provider {
	return &Provider{}
}

func (p *Provider) Name() string {
	return "memory"
}

func (p *Provider) StartSession(_ context.Context, req provider.StartRequest) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.StartErr != nil {
		return p.StartErr
	}
	p.Started = append(p.Started, req)
	return nil
}

func (p *Provider) StopSession(_ context.Context, req provider.StopRequest) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.StopErr != nil {
		return p.StopErr
	}
	p.Stopped = append(p.Stopped, req)
	return nil
}
