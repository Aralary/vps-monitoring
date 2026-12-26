package app

import (
	"github.com/Aralary/vps-monitoring/internal/agent/config"
	"github.com/Aralary/vps-monitoring/internal/agent/infrastructure/cpu"
	"github.com/Aralary/vps-monitoring/internal/agent/infrastructure/disk"
	"github.com/Aralary/vps-monitoring/internal/agent/infrastructure/memory"
	"github.com/Aralary/vps-monitoring/internal/agent/infrastructure/network"
	"github.com/Aralary/vps-monitoring/internal/agent/infrastructure/uptime"
	"github.com/Aralary/vps-monitoring/internal/agent/usecase"
)

func newCollector(cfg config.Config) (*usecase.Collector, error) {
	sources := usecase.SystemSources{
		CPU:     cpu.New().Read,
		Memory:  memory.New().Read,
		Network: network.New(cfg.NetworkInterface).Read,
	}
	return usecase.NewSystem(cfg.Interval, cfg.Timeout, sources, uptime.New(), disk.New())
}
