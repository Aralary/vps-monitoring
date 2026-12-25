package collector

import (
	"context"
	"maps"
	"sync"
	"time"
)

type reading struct {
	module registered
	values map[string]float64
	at     time.Time
}

// Once attempts every source once in parallel. A timeout counts as a completed
// attempt, so the first fast source cannot hide the others from a one-shot run.
func (c *Collector) Once(ctx context.Context) (Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	if !c.started.CompareAndSwap(false, true) {
		return Snapshot{}, errAlreadyStarted
	}
	var workers sync.WaitGroup
	for _, module := range c.modules {
		workers.Go(func() {
			r, _ := module.sample(ctx)
			c.update(module, r.values, r.at)
		})
	}
	workers.Wait()
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	return c.Snapshot(), nil
}

// Run starts each module immediately, then polls on its own interval.
// The optional emit callback receives snapshots serially, once per module
// update. It should return promptly. A Collector can only be run once.
func (c *Collector) Run(ctx context.Context, emit func(Snapshot) error) error {
	if !c.started.CompareAndSwap(false, true) {
		return errAlreadyStarted
	}
	ctx, cancel := context.WithCancel(ctx)
	var workers sync.WaitGroup
	defer func() {
		cancel()
		workers.Wait()
	}()
	updates := make(chan reading)
	for _, module := range c.modules {
		workers.Go(func() { module.poll(ctx, updates) })
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case r := <-updates:
			if ctx.Err() != nil {
				return nil
			}
			c.update(r.module, r.values, r.at)
			if emit != nil {
				if err := emit(c.Snapshot()); err != nil {
					return err
				}
			}
		}
	}
}

func (m registered) poll(ctx context.Context, updates chan<- reading) {
	ticker := time.NewTicker(m.Interval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		r, pending := m.sample(ctx)
		select {
		case updates <- r:
		case <-ctx.Done():
			return
		}

		// If a source ignores cancellation, publish a failed reading on time
		// but never start a second call or accept the late result.
		if pending != nil {
			select {
			case <-pending:
			case <-ctx.Done():
				return
			}
		}
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return
		}
	}
}

// The buffered channel lets a late source finish even after shutdown.
func (m registered) sample(ctx context.Context) (reading, <-chan map[string]float64) {
	attempt, cancel := context.WithTimeout(ctx, m.Timeout)
	defer cancel()
	done := make(chan map[string]float64, 1)
	go func() {
		values, err := m.Source.Collect(attempt)
		if err != nil {
			values = nil
		}
		done <- maps.Clone(values)
	}()
	select {
	case values := <-done:
		now := time.Now()
		deadline, _ := attempt.Deadline()
		if attempt.Err() != nil || !now.Before(deadline) {
			values = nil
		}
		return reading{m, values, now.UTC()}, nil
	case <-attempt.Done():
		return reading{m, nil, time.Now().UTC()}, done
	}
}
