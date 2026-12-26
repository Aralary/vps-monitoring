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
	SampledAt    time.Time    `json:"sampled_at"`
	ExtraMetrics []metricJSON `json:"extra_metrics"`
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
	line := snapshotJSON{SampledAt: s.SampledAt}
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
