// Package domain defines the agent's metrics and their validity rules.
package domain

import (
	"errors"
	"math"
	"regexp"
	"strings"
	"time"
)

type View string

const (
	Number    View = "number"
	Bar       View = "bar"
	Sparkline View = "sparkline"
)

type Descriptor struct {
	ID    string
	Label string
	Unit  string
	View  View
}

var metricID = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$`)

func (d Descriptor) Validate() error {
	if !metricID.MatchString(d.ID) || strings.TrimSpace(d.Label) == "" {
		return errors.New("invalid ID or label")
	}
	if d.View != Number && d.View != Sparkline && !(d.View == Bar && d.Unit == "%") {
		return errors.New("invalid view or unit")
	}
	return nil
}

type Metric struct {
	Descriptor
	Value     *float64
	SampledAt *time.Time
}

// Update clears unavailable readings while retaining the last successful timestamp.
func (m *Metric) Update(values map[string]float64, at time.Time) {
	m.Value = nil
	value, ok := values[m.ID]
	if !ok || math.IsNaN(value) || math.IsInf(value, 0) {
		return
	}
	if m.Unit == "%" && (value < 0 || value > 100) {
		return
	}
	m.Value = &value
	m.SampledAt = &at
}
