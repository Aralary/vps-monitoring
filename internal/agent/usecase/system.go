package usecase

import (
	"context"
	"errors"
	"time"

	"github.com/Aralary/vps-monitoring/internal/agent/domain"
)

// NewSystem samples the host and its extra metrics on one clock. Each source
// has its own timeout, but only the complete round is visible to the client.
func NewSystem(interval, timeout time.Duration, sources SystemSources, extras ...Source) (*Collector, error) {
	if interval <= 0 || timeout <= 0 || sources.CPU == nil || sources.Memory == nil || sources.Network == nil {
		return nil, errors.New("invalid system collection settings")
	}
	c := &Collector{}
	c.latest.System = &domain.System{}
	modules := make([]Module, len(extras))
	for i, source := range extras {
		modules[i] = Module{Source: source, Interval: interval, Timeout: timeout}
	}
	probes, err := c.register(modules)
	if err != nil {
		return nil, err
	}
	probes = append(probes,
		&probe{timeout: timeout, read: sources.cpu, missing: setCPU(nil)},
		&probe{timeout: timeout, read: sources.memory, missing: setMemory(nil)},
		&probe{timeout: timeout, read: sources.network, missing: setNetwork(nil)},
	)
	c.groups = []group{{interval: interval, probes: probes}}
	return c, nil
}

func (s SystemSources) cpu(ctx context.Context) update {
	value, err := s.CPU(ctx)
	if err != nil || !(value >= 0 && value <= 100) {
		return nil
	}
	return setCPU(&value)
}

func (s SystemSources) memory(ctx context.Context) update {
	used, total, err := s.Memory(ctx)
	if err != nil || total == 0 || used > total {
		return nil
	}
	return setMemory(&domain.Memory{UsedBytes: used, TotalBytes: total})
}

func (s SystemSources) network(ctx context.Context) update {
	n, err := s.Network(ctx)
	if err != nil || n == nil || !domain.ValidInterface(n.Interface) {
		return nil
	}
	value := n.Clone()
	if !domain.ValidRate(value.RXBytesPerSec) {
		value.RXBytesPerSec = nil
	}
	if !domain.ValidRate(value.TXBytesPerSec) {
		value.TXBytesPerSec = nil
	}
	return setNetwork(value)
}

func setCPU(v *float64) update {
	return func(s *domain.Snapshot, _ time.Time) { s.System.CPUPercent = v }
}

func setMemory(v *domain.Memory) update {
	return func(s *domain.Snapshot, _ time.Time) { s.System.Memory = v }
}

func setNetwork(v *domain.Network) update {
	return func(s *domain.Snapshot, _ time.Time) { s.System.Network = v }
}
