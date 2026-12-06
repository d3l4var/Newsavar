package collector

import (
	"context"
	"fmt"
	"sort"
	"sync"

	"github.com/d3l4var/Newsavar/internal/collector/domain"
)

type Registry struct {
	mu         sync.RWMutex
	collectors map[string]domain.Collector
}

func NewRegistry() *Registry { return &Registry{collectors: make(map[string]domain.Collector)} }

func (r *Registry) Register(c domain.Collector) error {
	if c == nil || c.Name() == "" {
		return fmt.Errorf("collector name is required")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.collectors[c.Name()]; exists {
		return fmt.Errorf("collector %q already registered", c.Name())
	}
	r.collectors[c.Name()] = c
	return nil
}

func (r *Registry) Get(name string) (domain.Collector, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	c, ok := r.collectors[name]
	return c, ok
}

func (r *Registry) Names() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.collectors))
	for name := range r.collectors {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (r *Registry) Run(ctx context.Context, name string) ([]domain.Item, error) {
	c, ok := r.Get(name)
	if !ok {
		return nil, fmt.Errorf("collector %q not found", name)
	}
	return c.Collect(ctx)
}
