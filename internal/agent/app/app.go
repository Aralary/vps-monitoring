// Package app wires the VPS agent and controls its process lifetime.
package app

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/Aralary/vps-monitoring/internal/agent/config"
	"github.com/Aralary/vps-monitoring/internal/agent/delivery/cli"
	"github.com/Aralary/vps-monitoring/internal/agent/infrastructure/uptime"
	"github.com/Aralary/vps-monitoring/internal/agent/usecase"
)

// ErrShutdownTimeout means cleanup exhausted its budget and output may still be blocked.
var ErrShutdownTimeout = errors.New("истекло время ожидания остановки сборщика")

// Run assembles the configured sources and streams their readings to stdout.
// On a shutdown timeout a blocked writer may still be in use until process exit.
func Run(ctx context.Context, cfg config.Config, stdout io.Writer) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	c, err := usecase.New(usecase.Module{
		Source:   uptime.New(),
		Interval: cfg.Interval,
		Timeout:  cfg.Timeout,
	})
	if err != nil {
		return errors.New("не удалось настроить сборщик")
	}
	return runCollector(ctx, cfg, c, stdout)
}

func runCollector(ctx context.Context, cfg config.Config, c *usecase.Collector, stdout io.Writer) error {
	handler := cli.NewHandler(c, stdout)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		var err error
		if cfg.Once {
			err = handler.Once(ctx)
		} else {
			err = handler.Stream(ctx, cfg.Count)
		}
		cancel() // Start the same shutdown budget on completion or output failure.
		c.Wait()
		done <- err
	}()

	// A signal starts the deadline even if a write to stdout is still blocked.
	<-ctx.Done()
	timer := time.NewTimer(cfg.ShutdownTimeout)
	defer timer.Stop()
	return waitForShutdown(done, timer.C)
}

func waitForShutdown(done <-chan error, deadline <-chan time.Time) error {
	select {
	case err := <-done:
		return err
	case <-deadline:
		// If both channels were ready, select may have picked the timer.
		select {
		case err := <-done:
			return err
		default:
			return ErrShutdownTimeout
		}
	}
}
