package disk

import (
	"context"
	"syscall"

	"github.com/Aralary/vps-monitoring/internal/agent/domain"
)

const id = "disk.root.used_percent"

type Source struct{}

func New() *Source { return &Source{} }

func (*Source) Describe() []domain.Descriptor {
	return []domain.Descriptor{{ID: id, Label: "Диск", Unit: "%", View: domain.Bar}}
}

func (s *Source) Collect(ctx context.Context) (map[string]float64, error) {
	percent, err := s.Read(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]float64{id: percent}, nil
}

func (*Source) Read(ctx context.Context) (float64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	var stats syscall.Statfs_t
	if err := syscall.Statfs("/", &stats); err != nil {
		return 0, err
	}
	// Statfs cannot be interrupted by context cancellation. Discard late data.
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	return usedPercent(stats.Blocks, stats.Bfree, stats.Bavail)
}
