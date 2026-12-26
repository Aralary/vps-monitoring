// Package usecase polls independent hosts and serializes completed results.
package usecase

import (
	"context"
	"sync"
	"time"

	"github.com/Aralary/vps-monitoring/internal/client/domain"
)

type Reader interface {
	Read(context.Context, domain.Server, bool) domain.Result
}

type Monitor struct {
	servers []domain.Server
	reader  Reader
}

func New(servers []domain.Server, reader Reader) *Monitor {
	return &Monitor{servers: servers, reader: reader}
}

func (m *Monitor) Online(ctx context.Context, id string) (domain.Result, bool) {
	for _, s := range m.servers {
		if s.ID == id {
			return m.reader.Read(ctx, s, true), true
		}
	}
	return domain.Result{}, false
}

// Once returns a result per configured host in configuration order.
func (m *Monitor) Once(ctx context.Context) []domain.Result {
	results := make([]domain.Result, len(m.servers))
	var workers sync.WaitGroup
	for i, s := range m.servers {
		workers.Go(func() { results[i] = m.reader.Read(ctx, s, false) })
	}
	workers.Wait()
	return results
}

// Stream allows one request per server in flight. Offline servers never delay
// the others and resume the configured cadence on their first successful read.
func (m *Monitor) Stream(ctx context.Context, interval time.Duration, send func(domain.Result) error) error {
	ctx, cancel := context.WithCancel(ctx)
	var workers sync.WaitGroup
	defer func() { cancel(); workers.Wait() }()
	results := make(chan domain.Result)
	for _, s := range m.servers {
		workers.Go(func() {
			delay := interval
			for ctx.Err() == nil {
				start := time.Now()
				result := m.reader.Read(ctx, s, false)
				select {
				case results <- result:
				case <-ctx.Done():
					return
				}
				if result.Status == domain.OK {
					delay = interval
				} else if delay < time.Minute {
					delay = min(2*delay, time.Minute)
				}
				select {
				case <-time.After(delay - time.Since(start)):
				case <-ctx.Done():
					return
				}
			}
		})
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case result := <-results:
			if ctx.Err() != nil {
				return nil
			}
			if err := send(result); err != nil {
				return err
			}
		}
	}
}
