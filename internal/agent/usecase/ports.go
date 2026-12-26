package usecase

import (
	"context"

	"github.com/Aralary/vps-monitoring/internal/agent/domain"
)

// Source describes a fixed set of metrics. Collect must respect cancellation.
// A missing ID marks only that reading unavailable. An error invalidates the
// entire source. Calls to the same module never overlap.
type Source interface {
	Describe() []domain.Descriptor
	Collect(context.Context) (map[string]float64, error)
}
