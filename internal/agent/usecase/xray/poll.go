package xray

import (
	"context"
	"time"
)

type reading[T any] struct {
	value T
	ok    bool
}

func poll[T any](ctx context.Context, m *Monitor, once bool, ready func(), interval time.Duration,
	read func(context.Context) (T, error), publish func(T, bool),
) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		var result reading[T]
		var pending <-chan reading[T]
		if ctx.Err() == nil {
			result, pending = sample(ctx, m, read)
			if ctx.Err() == nil {
				publish(result.value, result.ok)
			}
		}
		if ready != nil {
			ready()
			ready = nil
		}
		if once || ctx.Err() != nil {
			return
		}
		// Never overlap reads from the same source, even if a call runs
		// beyond its deadline. Its late result is discarded.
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

func sample[T any](ctx context.Context, m *Monitor, read func(context.Context) (T, error)) (reading[T], <-chan reading[T]) {
	attempt, cancel := context.WithTimeout(ctx, m.timeout)
	defer cancel()
	done := make(chan reading[T], 1)
	m.calls.Go(func() {
		value, err := read(attempt)
		done <- reading[T]{value, err == nil}
	})
	select {
	case result := <-done:
		deadline, _ := attempt.Deadline()
		result.ok = result.ok && attempt.Err() == nil && time.Now().Before(deadline)
		return result, nil
	case <-attempt.Done():
		return reading[T]{}, done
	}
}
