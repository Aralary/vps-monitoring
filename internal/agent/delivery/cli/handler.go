package cli

import (
	"context"
	"errors"
	"io"

	"github.com/Aralary/vps-monitoring/internal/agent/domain"
)

// Collector is the part of the collection service used by the command line.
type Collector interface {
	Once(context.Context) (domain.Snapshot, error)
	Run(context.Context, func(domain.Snapshot) error) error
}

type Handler struct {
	collector Collector
	writer    *Writer
}

func NewHandler(c Collector, stdout io.Writer) *Handler {
	return &Handler{collector: c, writer: NewWriter(stdout)}
}

// Once waits for all sources before writing a single snapshot.
func (h *Handler) Once(ctx context.Context) error {
	snapshot, err := h.collector.Once(ctx)
	if errors.Is(err, context.Canceled) {
		return nil
	}
	if err != nil {
		return err
	}
	return h.writer.Write(snapshot)
}

// Stream counts complete JSON lines. A zero limit keeps the stream open until cancellation.
func (h *Handler) Stream(ctx context.Context, limit int) error {
	if limit == 0 {
		return h.collector.Run(ctx, h.writer.Write)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	return h.collector.Run(ctx, func(s domain.Snapshot) error {
		if err := h.writer.Write(s); err != nil {
			return err
		}
		limit--
		if limit == 0 {
			cancel()
		}
		return nil
	})
}
