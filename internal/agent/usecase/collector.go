// Package usecase schedules independent metric sources and keeps the latest readings.
package usecase

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Aralary/vps-monitoring/internal/agent/domain"
)

type Module struct {
	Source   Source
	Interval time.Duration
	Timeout  time.Duration
}

type Collector struct {
	modules []registered
	started atomic.Bool
	calls   sync.WaitGroup
	mu      sync.RWMutex
	latest  domain.Snapshot
}

var errAlreadyStarted = errors.New("collector already started")

// Each module owns a contiguous range in the snapshot, in registration order.
type registered struct {
	Module
	start, end int
}

// New registers a fixed set of modules and validates it before starting any work.
func New(modules ...Module) (*Collector, error) {
	if len(modules) == 0 {
		return nil, errors.New("at least one module is required")
	}
	c := &Collector{}
	seen := make(map[string]bool)
	for i, m := range modules {
		if m.Source == nil || m.Interval <= 0 || m.Timeout <= 0 {
			return nil, fmt.Errorf("module %d requires a source and positive interval and timeout", i)
		}
		descriptors := m.Source.Describe()
		if len(descriptors) == 0 {
			return nil, fmt.Errorf("module %d has no metrics", i)
		}
		start := len(c.latest.Metrics)
		for j, d := range descriptors {
			if err := d.Validate(); err != nil {
				return nil, fmt.Errorf("module %d metric %d: %w", i, j, err)
			}
			if seen[d.ID] {
				return nil, fmt.Errorf("module %d metric %d has a duplicate ID", i, j)
			}
			seen[d.ID] = true
			c.latest.Metrics = append(c.latest.Metrics, domain.Metric{Descriptor: d})
		}
		c.modules = append(c.modules, registered{m, start, len(c.latest.Metrics)})
	}
	return c, nil
}

// Snapshot returns an independent copy that callers may retain or modify.
func (c *Collector) Snapshot() domain.Snapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.latest.Clone()
}

func (c *Collector) update(m registered, values map[string]float64, at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	// Independent modules can publish in a different order than they finish.
	if at.After(c.latest.SampledAt) {
		c.latest.SampledAt = at
	}
	for i := m.start; i < m.end; i++ {
		c.latest.Metrics[i].Update(values, at)
	}
}
