//go:build !linux

package app

import (
	"github.com/Aralary/vps-monitoring/internal/agent/config"
	"github.com/Aralary/vps-monitoring/internal/agent/infrastructure/uptime"
	"github.com/Aralary/vps-monitoring/internal/agent/usecase"
)

func newCollector(cfg config.Config) (*usecase.Collector, error) {
	return usecase.New(usecase.Module{
		Source:   uptime.New(),
		Interval: cfg.Interval,
		Timeout:  cfg.Timeout,
	})
}
