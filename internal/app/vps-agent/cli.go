package vpsagent

import (
	"context"
	"encoding/json"
	"errors"
	"io"

	"github.com/Aralary/vps-monitoring/internal/collector"
)

// Run writes one JSON snapshot per line. Cancellation starts a bounded shutdown.
// On a shutdown timeout a blocked writer may still be in use until process exit.
func Run(ctx context.Context, cfg Config, stdout io.Writer) error {
	if err := cfg.validate(); err != nil {
		return err
	}
	a, err := newAgent(cfg)
	if err != nil {
		return errors.New("не удалось настроить сборщик")
	}

	encoder := json.NewEncoder(stdout)
	err = a.run(ctx, func(s collector.Snapshot) error { return encoder.Encode(s) })
	if err != nil && !errors.Is(err, ErrShutdownTimeout) {
		return errors.New("не удалось вывести снимок метрик")
	}
	return err
}
