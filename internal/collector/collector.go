// Package collector schedules independent metric sources and keeps the latest readings.
package collector

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type View string

const (
	Number    View = "number"
	Bar       View = "bar"
	Sparkline View = "sparkline"
)

type Descriptor struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Unit  string `json:"unit"`
	View  View   `json:"view"`
}

// Source describes a fixed set of metrics. Collect must respect cancellation.
// A missing ID marks only that reading unavailable. An error invalidates the
// entire source. Calls to the same module never overlap.
type Source interface {
	Describe() []Descriptor
	Collect(context.Context) (map[string]float64, error)
}

type Module struct {
	Source   Source
	Interval time.Duration
	Timeout  time.Duration
}

// Metric retains the last successful timestamp even when Value becomes nil.
type Metric struct {
	Descriptor
	Value     *float64   `json:"value"`
	SampledAt *time.Time `json:"sampled_at"`
}

type Snapshot struct {
	SampledAt    time.Time `json:"sampled_at"`
	ExtraMetrics []Metric  `json:"extra_metrics"`
}

type Collector struct {
	modules []registered
	started atomic.Bool
	calls   sync.WaitGroup
	mu      sync.RWMutex
	latest  Snapshot
}

var errAlreadyStarted = errors.New("collector already started")

// Each module owns a contiguous range in the snapshot, in registration order.
type registered struct {
	Module
	start, end int
}

var metricID = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$`)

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
		start := len(c.latest.ExtraMetrics)
		for j, d := range descriptors {
			if !metricID.MatchString(d.ID) || strings.TrimSpace(d.Label) == "" {
				return nil, fmt.Errorf("module %d metric %d has invalid ID or label", i, j)
			}
			if seen[d.ID] {
				return nil, fmt.Errorf("module %d metric %d has a duplicate ID", i, j)
			}
			if d.View != Number && d.View != Sparkline && !(d.View == Bar && d.Unit == "%") {
				return nil, fmt.Errorf("module %d metric %d has invalid view or unit", i, j)
			}
			seen[d.ID] = true
			c.latest.ExtraMetrics = append(c.latest.ExtraMetrics, Metric{Descriptor: d})
		}
		c.modules = append(c.modules, registered{m, start, len(c.latest.ExtraMetrics)})
	}
	return c, nil
}

// Snapshot returns an independent copy that callers may retain or modify.
func (c *Collector) Snapshot() Snapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	s := c.latest
	s.ExtraMetrics = make([]Metric, len(c.latest.ExtraMetrics))
	for i, metric := range c.latest.ExtraMetrics {
		if metric.Value != nil {
			value := *metric.Value
			metric.Value = &value
		}
		if metric.SampledAt != nil {
			at := *metric.SampledAt
			metric.SampledAt = &at
		}
		s.ExtraMetrics[i] = metric
	}
	return s
}

func (c *Collector) update(m registered, values map[string]float64, at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	// Independent modules can publish in a different order than they finish.
	if at.After(c.latest.SampledAt) {
		c.latest.SampledAt = at
	}
	for i := m.start; i < m.end; i++ {
		metric := &c.latest.ExtraMetrics[i]
		metric.Value = nil
		value, ok := values[metric.ID]
		if !ok || math.IsNaN(value) || math.IsInf(value, 0) {
			continue
		}
		if metric.Unit == "%" && (value < 0 || value > 100) {
			continue
		}
		metric.Value = &value
		metric.SampledAt = &at
	}
}
