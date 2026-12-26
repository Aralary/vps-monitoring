// Package usecase schedules independent metric sources and keeps the latest readings.
package usecase

import (
	"context"
	"errors"
	"fmt"
	"maps"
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
	groups  []group
	started atomic.Bool
	calls   sync.WaitGroup
	mu      sync.RWMutex
	latest  domain.Snapshot
}

var errAlreadyStarted = errors.New("collector already started")

// A group publishes one snapshot after all its probes finish or time out.
type group struct {
	interval time.Duration
	probes   []*probe
}

// An update owns its result until it is applied to the cache under the write lock.
type update func(*domain.Snapshot, time.Time)

type probe struct {
	timeout time.Duration
	read    func(context.Context) update
	missing update
	pending <-chan update
}

// New registers a fixed set of modules and validates it before starting any work.
func New(modules ...Module) (*Collector, error) {
	if len(modules) == 0 {
		return nil, errors.New("at least one module is required")
	}
	c := &Collector{}
	probes, err := c.register(modules)
	if err != nil {
		return nil, err
	}
	for i, p := range probes {
		c.groups = append(c.groups, group{interval: modules[i].Interval, probes: []*probe{p}})
	}
	return c, nil
}

func (c *Collector) register(modules []Module) ([]*probe, error) {
	probes := make([]*probe, 0, len(modules))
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
		probes = append(probes, metricProbe(m, start, len(c.latest.Metrics)))
	}
	return probes, nil
}

// Each module owns a contiguous range of descriptors in registration order.
func metricProbe(m Module, start, end int) *probe {
	apply := func(values map[string]float64) update {
		return func(s *domain.Snapshot, at time.Time) {
			for i := start; i < end; i++ {
				s.Metrics[i].Update(values, at)
			}
		}
	}
	return &probe{
		timeout: m.Timeout,
		missing: apply(nil),
		read: func(ctx context.Context) update {
			values, err := m.Source.Collect(ctx)
			if err != nil {
				return nil
			}
			return apply(maps.Clone(values))
		},
	}
}

// Snapshot returns an independent copy that callers may retain or modify.
func (c *Collector) Snapshot() domain.Snapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.latest.Clone()
}

func (c *Collector) publish(readings []reading) {
	c.mu.Lock()
	defer c.mu.Unlock()
	// A system round replaces every reading. Independent groups may finish
	// out of order, but must never pin the snapshot to a pre-correction future.
	if len(c.groups) == 1 || c.latest.SampledAt.After(time.Now()) {
		c.latest.SampledAt = time.Time{}
	}
	for _, r := range readings {
		if r.at.After(c.latest.SampledAt) {
			c.latest.SampledAt = r.at
		}
		r.apply(&c.latest, r.at)
	}
}
