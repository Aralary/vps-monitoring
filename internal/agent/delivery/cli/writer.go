// Package cli writes agent snapshots as JSON Lines.
package cli

import (
	"encoding/json"
	"errors"
	"io"
	"time"

	"github.com/Aralary/vps-monitoring/internal/agent/domain"
)

type snapshotJSON struct {
	SampledAt time.Time `json:"sampled_at"`
	*systemJSON
	Xray         *xrayJSON    `json:"xray,omitempty"`
	ExtraMetrics []metricJSON `json:"extra_metrics"`
}

type xrayJSON struct {
	OnlineAccounts    *int       `json:"online_accounts"`
	AccountsSampledAt *time.Time `json:"accounts_sampled_at"`
	EstablishedTCP    *int       `json:"established_tcp"`
}

// Embedding a nil *systemJSON omits the entire group on platforms without
// system collection. A configured group always includes all three fields.
type systemJSON struct {
	CPUPercent *float64     `json:"cpu_percent"`
	Memory     *memoryJSON  `json:"memory"`
	Network    *networkJSON `json:"network"`
}

type memoryJSON struct {
	UsedBytes   uint64  `json:"used_bytes"`
	TotalBytes  uint64  `json:"total_bytes"`
	UsedPercent float64 `json:"used_percent"`
}

type networkJSON struct {
	Interface     *string  `json:"interface"`
	State         *string  `json:"state"`
	RXBytesPerSec *float64 `json:"rx_bytes_per_sec"`
	TXBytesPerSec *float64 `json:"tx_bytes_per_sec"`
}

func systemFields(s *domain.System) *systemJSON {
	if s == nil {
		return nil
	}
	fields := &systemJSON{CPUPercent: s.CPUPercent}
	if m := s.Memory; m != nil {
		fields.Memory = &memoryJSON{
			UsedBytes: m.UsedBytes, TotalBytes: m.TotalBytes, UsedPercent: m.UsedPercent(),
		}
	}
	if n := s.Network; n != nil {
		fields.Network = &networkJSON{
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

type metricJSON struct {
	ID        string      `json:"id"`
	Label     string      `json:"label"`
	Unit      string      `json:"unit"`
	View      domain.View `json:"view"`
	Value     *float64    `json:"value"`
	SampledAt *time.Time  `json:"sampled_at"`
}

type Writer struct {
	encoder *json.Encoder
}

func NewWriter(out io.Writer) *Writer {
	return &Writer{encoder: json.NewEncoder(out)}
}

// Write emits one complete snapshot, preserving missing readings as JSON null.
func (w *Writer) Write(s domain.Snapshot) error {
	line := snapshotJSON{SampledAt: s.SampledAt, systemJSON: systemFields(s.System)}
	if x := s.Xray; x != nil {
		line.Xray = &xrayJSON{x.OnlineAccounts, x.AccountsSampledAt, x.EstablishedTCP}
	}
	if s.Metrics != nil {
		line.ExtraMetrics = make([]metricJSON, len(s.Metrics))
	}
	for i, m := range s.Metrics {
		line.ExtraMetrics[i] = metricJSON{
			ID: m.ID, Label: m.Label, Unit: m.Unit, View: m.View,
			Value: m.Value, SampledAt: m.SampledAt,
		}
	}
	if err := w.encoder.Encode(line); err != nil {
		return errors.New("не удалось вывести снимок метрик")
	}
	return nil
}
