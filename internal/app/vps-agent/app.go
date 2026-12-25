// Package vpsagent assembles the VPS agent and controls its collection modes.
package vpsagent

import (
	"context"
	"errors"
	"time"

	"github.com/Aralary/vps-monitoring/internal/collector"
	"github.com/Aralary/vps-monitoring/internal/uptime"
)

type config struct {
	once     bool
	interval time.Duration
	timeout  time.Duration
}

type agent struct {
	collector *collector.Collector
	once      bool
}

func newAgent(cfg config) (*agent, error) {
	c, err := collector.New(collector.Module{
		Source:   uptime.New(),
		Interval: cfg.interval,
		Timeout:  cfg.timeout,
	})
	if err != nil {
		return nil, err
	}
	return &agent{collector: c, once: cfg.once}, nil
}

func (a *agent) run(ctx context.Context, emit func(collector.Snapshot) error) error {
	if !a.once {
		return a.collector.Run(ctx, emit)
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
