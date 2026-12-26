// Package vpsagent assembles the VPS agent and controls its collection modes.
package vpsagent

import (
	"context"
	"errors"
	"time"

	"github.com/Aralary/vps-monitoring/internal/collector"
	"github.com/Aralary/vps-monitoring/internal/uptime"
)

// ErrShutdownTimeout means cleanup exhausted its budget and output may still be blocked.
var ErrShutdownTimeout = errors.New("истекло время ожидания остановки сборщика")

type agent struct {
	collector *collector.Collector
	cfg       Config
}

func newAgent(cfg Config) (*agent, error) {
	c, err := collector.New(collector.Module{
		Source:   uptime.New(),
		Interval: cfg.Interval,
		Timeout:  cfg.Timeout,
	})
	if err != nil {
		return nil, err
	}
	return &agent{collector: c, cfg: cfg}, nil
}

func (a *agent) run(ctx context.Context, emit func(collector.Snapshot) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		err := a.collect(ctx, cancel, emit)
		cancel() // Start the same shutdown budget on completion or output failure.
		a.collector.Wait()
		done <- err
	}()

	// A signal starts the deadline even if a write to stdout is still blocked.
	<-ctx.Done()
	timer := time.NewTimer(a.cfg.ShutdownTimeout)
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

func (a *agent) collect(ctx context.Context, cancel context.CancelFunc, emit func(collector.Snapshot) error) error {
	if !a.cfg.Once {
		remaining := a.cfg.Count
		return a.collector.Run(ctx, func(s collector.Snapshot) error {
			if err := emit(s); err != nil {
				return err
			}
			if remaining > 0 {
				remaining--
				if remaining == 0 {
					cancel()
				}
			}
			return nil
		})
	}
	snapshot, err := a.collector.Once(ctx)
	if errors.Is(err, context.Canceled) {
		return nil
	}
	if err != nil {
		return err
	}
	return emit(snapshot)
}
