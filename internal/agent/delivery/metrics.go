// Package delivery maps domain snapshots to the public wire format.
package delivery

import (
	"github.com/Aralary/vps-monitoring/internal/agent/domain"
	"github.com/Aralary/vps-monitoring/internal/protocol"
)

func systemFields(s *domain.System) *protocol.System {
	if s == nil {
		return nil
	}
	fields := &protocol.System{CPUPercent: s.CPUPercent}
	if m := s.Memory; m != nil {
		fields.Memory = &protocol.Memory{
			UsedBytes: m.UsedBytes, TotalBytes: m.TotalBytes, UsedPercent: m.UsedPercent(),
		}
	}
	if n := s.Network; n != nil {
		fields.Network = &protocol.Network{
			Interface: nullableString(n.Interface), State: nullableString(n.State),
			RXBytesPerSec: n.RXBytesPerSec, TXBytesPerSec: n.TXBytesPerSec,
		}
	}
	return fields
}

func nullableString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func Metrics(s domain.Snapshot) protocol.Metrics {
	line := protocol.Metrics{SampledAt: s.SampledAt, System: systemFields(s.System)}
	if x := s.Xray; x != nil {
		line.Xray = &protocol.Xray{OnlineAccounts: x.OnlineAccounts, AccountsSampledAt: x.AccountsSampledAt, EstablishedTCP: x.EstablishedTCP}
	}
	if s.Metrics != nil {
		line.ExtraMetrics = make([]protocol.ExtraMetric, len(s.Metrics))
	}
	for i, m := range s.Metrics {
		line.ExtraMetrics[i] = protocol.ExtraMetric{
			ID: m.ID, Label: m.Label, Unit: m.Unit, View: string(m.View),
			Value: m.Value, SampledAt: m.SampledAt,
		}
	}
	return line
}

func Online(o domain.Online) protocol.Online {
	aliases := o.Aliases
	if aliases == nil {
		aliases = []string{}
	}
	return protocol.Online{AccountsSampledAt: o.SampledAt, OnlineAccounts: o.Count(), Aliases: aliases, UnlabeledCount: o.UnlabeledCount}
}
