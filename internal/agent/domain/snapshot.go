package domain

import (
	"slices"
	"time"
)

type Snapshot struct {
	SampledAt time.Time
	System    *System
	Xray      *Xray
	Metrics   []Metric
}

// Clone returns an independent snapshot that callers may retain or modify.
func (s Snapshot) Clone() Snapshot {
	if x := s.Xray; x != nil {
		s.Xray = &Xray{
			OnlineAccounts: cloneValue(x.OnlineAccounts), AccountsSampledAt: cloneValue(x.AccountsSampledAt),
			EstablishedTCP: cloneValue(x.EstablishedTCP),
		}
	}
	if s.System != nil {
		s.System = s.System.Clone()
	}
	s.Metrics = slices.Clone(s.Metrics)
	for i := range s.Metrics {
		m := &s.Metrics[i]
		m.Value = cloneValue(m.Value)
		m.SampledAt = cloneValue(m.SampledAt)
	}
	return s
}
