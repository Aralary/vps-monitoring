package domain

import (
	"slices"
	"time"
)

type Snapshot struct {
	SampledAt time.Time
	Metrics   []Metric
}

// Clone returns an independent snapshot that callers may retain or modify.
func (s Snapshot) Clone() Snapshot {
	s.Metrics = slices.Clone(s.Metrics)
	for i := range s.Metrics {
		m := &s.Metrics[i]
		if m.Value != nil {
			value := *m.Value
			m.Value = &value
		}
		if m.SampledAt != nil {
			at := *m.SampledAt
			m.SampledAt = &at
		}
	}
	return s
}
