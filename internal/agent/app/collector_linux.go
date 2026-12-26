package app

import (
	"github.com/Aralary/vps-monitoring/internal/agent/config"
	"github.com/Aralary/vps-monitoring/internal/agent/infrastructure/cpu"
	"github.com/Aralary/vps-monitoring/internal/agent/infrastructure/disk"
	"github.com/Aralary/vps-monitoring/internal/agent/infrastructure/memory"
	"github.com/Aralary/vps-monitoring/internal/agent/infrastructure/network"
	"github.com/Aralary/vps-monitoring/internal/agent/infrastructure/uptime"
	"github.com/Aralary/vps-monitoring/internal/agent/infrastructure/xray"
	"github.com/Aralary/vps-monitoring/internal/agent/usecase"
	monitor "github.com/Aralary/vps-monitoring/internal/agent/usecase/xray"
)

func newCollector(cfg config.Config) (*usecase.Host, error) {
	sources := usecase.SystemSources{
		CPU:     cpu.New().Read,
		Memory:  memory.New().Read,
		Network: network.New(cfg.NetworkInterface).Read,
	}
	system, err := usecase.NewSystem(cfg.Interval, cfg.Timeout, sources, uptime.New(), disk.New())
	if err != nil {
		return nil, err
	}
	x := cfg.Xray
	if x == nil {
		x = &config.Xray{}
	}
	accounts, err := xray.NewAccounts(x.Binary, x.StatsServer, x.PollAccounts(), x.Aliases)
	if err != nil {
		return nil, err
	}
	tcp, err := xray.NewTCP(x.TCPPorts)
	if err != nil {
		return nil, err
	}
	stats, err := monitor.New(accounts, tcp, cfg.Interval, cfg.Timeout, x.WaitForUser)
	if err != nil {
		return nil, err
	}
	return usecase.NewHost(system, stats), nil
}
