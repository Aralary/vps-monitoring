package app

import (
	"context"
	"errors"
	"time"

	"github.com/Aralary/vps-monitoring/internal/agent/config"
	"github.com/Aralary/vps-monitoring/internal/agent/delivery/api"
)

// Run both workers under the same shutdown budget. Startup failure of either
// worker cancels its sibling. No metrics are sent to stdout in service mode.
func serve(ctx context.Context, cfg config.API, grace time.Duration, c collector) error {
	source, ok := c.(api.Source)
	if !ok {
		return errors.New("режим HTTPS доступен в Linux")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan error, 2)
	go func() {
		err := c.Run(ctx, nil)
		cancel()
		c.Wait()
		results <- err
	}()
	go func() {
		err := api.Serve(ctx, cfg, source, grace)
		cancel()
		results <- err
	}()
	<-ctx.Done()
	timer := time.NewTimer(grace)
	defer timer.Stop()
	first := waitForShutdown(results, timer.C)
	if errors.Is(first, ErrShutdownTimeout) {
		return first
	}
	return errors.Join(first, waitForShutdown(results, timer.C))
}
