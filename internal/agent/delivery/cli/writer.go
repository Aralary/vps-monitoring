// Package cli writes agent snapshots as JSON Lines.
package cli

import (
	"encoding/json"
	"errors"
	"io"

	"github.com/Aralary/vps-monitoring/internal/agent/delivery"
	"github.com/Aralary/vps-monitoring/internal/agent/domain"
)

type Writer struct {
	encoder *json.Encoder
}

func NewWriter(out io.Writer) *Writer {
	return &Writer{encoder: json.NewEncoder(out)}
}

// Write emits one complete snapshot, preserving missing readings as JSON null.
func (w *Writer) Write(s domain.Snapshot) error {
	if err := w.encoder.Encode(delivery.Metrics(s)); err != nil {
		return errors.New("не удалось вывести снимок метрик")
	}
	return nil
}
