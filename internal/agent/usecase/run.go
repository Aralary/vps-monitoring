package usecase

import (
	"context"
	"sync"
	"time"

	"github.com/Aralary/vps-monitoring/internal/agent/domain"
)

type reading struct {
	apply update
	at    time.Time
}

// Once attempts every source once in parallel. A timeout counts as a completed
// attempt, so the first fast source cannot hide the others from a one-shot run.
func (c *Collector) Once(ctx context.Context) (domain.Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return domain.Snapshot{}, err
	}
	if !c.started.CompareAndSwap(false, true) {
		return domain.Snapshot{}, errAlreadyStarted
	}
	var all []*probe
	for _, g := range c.groups {
		all = append(all, g.probes...)
	}
	c.publish(c.sampleAll(ctx, all))
	if err := ctx.Err(); err != nil {
		return domain.Snapshot{}, err
	}
	return c.Snapshot(), nil
}

// Run starts each group immediately, then polls on its own interval.
// The optional emit callback receives snapshots serially, once per group
// update. It should return promptly. A Collector can only be run once.
func (c *Collector) Run(ctx context.Context, emit func(domain.Snapshot) error) error {
	if !c.started.CompareAndSwap(false, true) {
		return errAlreadyStarted
	}
	ctx, cancel := context.WithCancel(ctx)
	var workers sync.WaitGroup
	defer func() {
		cancel()
		workers.Wait()
	}()
	updates := make(chan []reading)
	for _, g := range c.groups {
		workers.Go(func() { c.poll(ctx, g, updates) })
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case r := <-updates:
			if ctx.Err() != nil {
				return nil
			}
			c.publish(r)
			if emit != nil {
				if err := emit(c.Snapshot()); err != nil {
					return err
				}
			}
		}
	}
}

// Wait waits for outstanding source calls, including timed-out calls.
// Call it only after Once or Run returns and all pollers have stopped.
// A source that ignores cancellation can block Wait indefinitely.
func (c *Collector) Wait() {
	c.calls.Wait()
}

func (c *Collector) poll(ctx context.Context, g group, updates chan<- []reading) {
	ticker := time.NewTicker(g.interval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		r := c.sampleAll(ctx, g.probes)
		select {
		case updates <- r:
		case <-ctx.Done():
			return
		}

		// A standalone module publishes once per attempt. While its late call
		// drains there are no other readings to publish on the next tick.
		if len(g.probes) == 1 && g.probes[0].pending != nil {
			select {
			case <-g.probes[0].pending:
				g.probes[0].pending = nil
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

func (c *Collector) sampleAll(ctx context.Context, probes []*probe) []reading {
	results := make([]reading, len(probes))
	var workers sync.WaitGroup
	for i, p := range probes {
		workers.Go(func() { results[i] = c.sample(ctx, p) })
	}
	workers.Wait()
	return results
}

// Only the group's poller touches pending. An uncooperative source cannot
// overlap itself or prevent the other probes from running on the next tick.
func (c *Collector) sample(ctx context.Context, p *probe) reading {
	if p.pending != nil {
		select {
		case <-p.pending:
			p.pending = nil
		default:
			return reading{p.missing, time.Now().UTC()}
		}
	}
	attempt, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	done := make(chan update, 1)
	c.calls.Go(func() { done <- p.read(attempt) })
	select {
	case apply := <-done:
		now := time.Now()
		deadline, _ := attempt.Deadline()
		if apply == nil || attempt.Err() != nil || !now.Before(deadline) {
			apply = p.missing
		}
		return reading{apply, now.UTC()}
	case <-attempt.Done():
		p.pending = done
		return reading{p.missing, time.Now().UTC()}
	}
}
