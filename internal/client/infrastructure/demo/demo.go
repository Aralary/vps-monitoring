// Package demo provides synthetic samples without opening a network connection.
package demo

import (
	"context"
	"math"
	"time"

	"github.com/Aralary/vps-monitoring/internal/client/domain"
	"github.com/Aralary/vps-monitoring/internal/protocol"
)

type Reader struct{}

func Servers() []domain.Server {
	return []domain.Server{{ID: "alpha", Name: "Fin-VPS"}, {ID: "beta", Name: "Neth-VPS"}}
}
func ptr[T any](v T) *T { return &v }
func (Reader) Read(_ context.Context, s domain.Server, online bool) domain.Result {
	now := time.Now().UTC()
	at := now.Truncate(10 * time.Second)
	users := &protocol.Online{AccountsSampledAt: at, OnlineAccounts: 3, Aliases: []string{"Клён", "Луна"}, UnlabeledCount: 1}
	phase := float64(now.Unix()%3600) / 10
	base := 24.0
	if s.ID == "beta" {
		phase += 4
		base = 53
		users.Aliases = []string{"Маяк"}
		users.OnlineAccounts = 1
		users.UnlabeledCount = 0
	}
	result := s.Result(domain.OK)
	if online {
		result.Online = users
		return result
	}
	cpu := base + 16*math.Sin(phase) + 5*math.Sin(phase*3)
	total := uint64(4 << 30)
	used := uint64(float64(total) * (.52 + .06*math.Cos(phase)))
	result.Metrics = &protocol.Metrics{
		SampledAt: now, System: &protocol.System{
			CPUPercent: &cpu, Memory: &protocol.Memory{UsedBytes: used, TotalBytes: total, UsedPercent: 100 * float64(used) / float64(total)},
			Network: &protocol.Network{Interface: ptr("demo0"), State: ptr("up"), RXBytesPerSec: ptr(2300000 + 900000*math.Sin(phase)), TXBytesPerSec: ptr(762500 + 300000*math.Cos(phase))}},
		Xray: &protocol.Xray{OnlineAccounts: &users.OnlineAccounts, AccountsSampledAt: &at, EstablishedTCP: ptr(12 + int(cpu))},
		ExtraMetrics: []protocol.ExtraMetric{
			{ID: "agent.uptime_seconds", Label: "Время работы сборщика", Unit: "s", View: "number", Value: ptr(float64(now.Unix() % 86400)), SampledAt: &now},
			{ID: "disk.root.used_percent", Label: "Диск", Unit: "%", View: "bar", Value: ptr(67.0), SampledAt: &now},
		},
	}
	return result
}
