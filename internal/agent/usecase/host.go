package usecase

import (
	"context"
	"sync/atomic"

	"github.com/Aralary/vps-monitoring/internal/agent/domain"
	"github.com/Aralary/vps-monitoring/internal/agent/usecase/xray"
)

// Host keeps the system cadence independent of the slower account poller.
// Only a separate, explicitly authorized operation can retrieve the aliases.
type Host struct {
	system  *Collector
	stats   *xray.Monitor
	started atomic.Bool
}

func NewHost(system *Collector, stats *xray.Monitor) *Host {
	return &Host{system: system, stats: stats}
}

func (h *Host) Once(ctx context.Context) (domain.Snapshot, error) {
	if ctx.Err() != nil {
		return domain.Snapshot{}, ctx.Err()
	}
	if !h.started.CompareAndSwap(false, true) {
		return domain.Snapshot{}, errAlreadyStarted
	}
	done := make(chan error, 1)
	go func() { done <- h.stats.Once(ctx) }()
	s, err := h.system.Once(ctx)
	statsErr := <-done
	if err != nil {
		return domain.Snapshot{}, err
	}
	if statsErr != nil {
		return domain.Snapshot{}, statsErr
	}
	return h.withCounts(s), nil
}

func (h *Host) Run(ctx context.Context, emit func(domain.Snapshot) error) error {
	if !h.started.CompareAndSwap(false, true) {
		return errAlreadyStarted
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- h.stats.Run(ctx); cancel() }()
	var send func(domain.Snapshot) error
	if emit != nil {
		send = func(s domain.Snapshot) error {
			select {
			case <-ctx.Done():
				return nil
			case <-h.stats.Ready():
			}
			if ctx.Err() != nil {
				return nil
			}
			return emit(h.withCounts(s))
		}
	}
	err := h.system.Run(ctx, send)
	cancel()
	statsErr := <-done
	if err != nil {
		return err
	}
	return statsErr
}

func (h *Host) withCounts(s domain.Snapshot) domain.Snapshot {
	x := h.stats.Snapshot()
	s.Xray = &x
	return s
}

func (h *Host) Snapshot() domain.Snapshot     { return h.withCounts(h.system.Snapshot()) }
func (h *Host) Online() (domain.Online, bool) { return h.stats.Online() }

func (h *Host) Wait() { h.system.Wait(); h.stats.Wait() }
