// Package uptime provides a portable metric for the lifetime of the agent.
package uptime

import (
	"context"
	"time"

	"github.com/Aralary/vps-monitoring/internal/collector"
)

const id = "agent.uptime_seconds"

type Source struct {
	start time.Time
}

func New() Source {
	return Source{start: time.Now()}
}

func (s Source) Describe() []collector.Descriptor {
	return []collector.Descriptor{{
		ID: id, Label: "Время работы сборщика", Unit: "s", View: collector.Number,
	}}
}

func (s Source) Collect(ctx context.Context) (map[string]float64, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return map[string]float64{id: float64(time.Since(s.start) / time.Second)}, nil
}
