package usecase_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Aralary/vps-monitoring/internal/agent/domain"
	"github.com/Aralary/vps-monitoring/internal/agent/usecase"
)

type scheduledSource struct {
	id   string
	read func() (float64, error)
}

func (s scheduledSource) Describe() []domain.Descriptor {
	return []domain.Descriptor{{ID: s.id, Label: s.id, Unit: "s", View: domain.Number}}
}

func (s scheduledSource) Collect(context.Context) (map[string]float64, error) {
	value, err := s.read()
	return map[string]float64{s.id: value}, err
}

func scheduled(id string, interval time.Duration, read func() (float64, error)) usecase.Module {
	return usecase.Module{Source: scheduledSource{id, read}, Interval: interval, Timeout: time.Second}
}

func checkReading(t *testing.T, m domain.Metric, want float64) {
	t.Helper()
	if m.Value == nil {
		t.Errorf("%s is unavailable, want %g", m.ID, want)
	} else if *m.Value != want {
		t.Errorf("%s = %g, want %g", m.ID, *m.Value, want)
	}
}

func TestWaitForOutstandingCalls(t *testing.T) {
	for _, tt := range []struct {
		name string
		once bool
		stop time.Duration
	}{
		{"Once timeout", true, time.Second},
		{"Run cancellation", false, time.Second / 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				slow := func(id string, delay time.Duration) usecase.Module {
					return scheduled(id, time.Second, func() (float64, error) {
						time.Sleep(delay) // Deliberately finish after cancellation.
						return 42, nil
					})
				}
				c, err := usecase.New(slow("a", 2*time.Second), slow("b", 3*time.Second))
				if err != nil {
					t.Fatal(err)
				}
				start := time.Now()
				if tt.once {
					_, err = c.Once(t.Context())
				} else {
					ctx, cancel := context.WithTimeout(t.Context(), tt.stop)
					defer cancel()
					err = c.Run(ctx, nil)
				}
				if elapsed := time.Since(start); err != nil || elapsed != tt.stop {
					t.Fatalf("returned after %v with %v, want %v and nil", elapsed, err, tt.stop)
				}
				c.Wait()
				if elapsed := time.Since(start); elapsed != 3*time.Second {
					t.Fatalf("Wait returned after %v, want 3s", elapsed)
				}
			})
		})
	}
}

func TestRunIndependentIntervals(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		elapsed := func() (float64, error) { return time.Since(start).Seconds(), nil }
		c, err := usecase.New(scheduled("fast", 2*time.Second, elapsed), scheduled("slow", 3*time.Second, elapsed))
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		time.AfterFunc(5*time.Second, cancel)
		updates := 0
		err = c.Run(ctx, func(domain.Snapshot) error {
			updates++
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		// Both start at zero. Subsequent samples occur at 2, 3 and 4 seconds.
		if updates != 5 {
			t.Fatalf("got %d updates, want 5", updates)
		}
		metrics := c.Snapshot().Metrics
		checkReading(t, metrics[0], 4)
		checkReading(t, metrics[1], 3)
	})
}

func TestRunPreservesLastSuccessAndRecoversToZero(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now().UTC()
		c, err := usecase.New(scheduled("test", 2*time.Second, func() (float64, error) {
			switch time.Since(start) {
			case 0:
				return 5, nil
			case 2 * time.Second:
				return 99, errors.New("source failed")
			default:
				return 0, nil
			}
		}))
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		stop := errors.New("output closed")
		var got []domain.Metric
		err = c.Run(ctx, func(s domain.Snapshot) error {
			got = append(got, s.Metrics[0])
			if len(got) == 3 {
				return stop
			}
			return nil
		})
		if !errors.Is(err, stop) || len(got) != 3 {
			t.Fatalf("got %d updates and error %v, want 3 and %v", len(got), err, stop)
		}
		checkReading(t, got[0], 5)
		if got[1].Value != nil {
			t.Errorf("source failure returned %g instead of null", *got[1].Value)
		}
		checkReading(t, got[2], 0)
		for i, want := range []time.Time{start, start, start.Add(4 * time.Second)} {
			if ts := got[i].SampledAt; ts == nil || *ts != want {
				t.Errorf("update %d timestamp = %v, want %v", i, ts, want)
			}
		}
	})
}

func TestRunIsolatesTimeoutAndDiscardsLateResult(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		var calls atomic.Int32
		slow := scheduled("slow", 2*time.Second, func() (float64, error) {
			if calls.Add(1) == 1 {
				time.Sleep(5 * time.Second) // Deliberately ignore cancellation across two ticks.
				return 42, nil
			}
			return 7, nil
		})
		fast := scheduled("fast", 2*time.Second, func() (float64, error) {
			return time.Since(start).Seconds(), nil
		})
		c, err := usecase.New(slow, fast)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan error, 1)
		var timeoutPublished bool
		var updates int
		go func() {
			done <- c.Run(ctx, func(s domain.Snapshot) error {
				updates++
				if time.Since(start) == time.Second {
					timeoutPublished = true
				}
				if m := s.Metrics[0]; m.Value != nil && *m.Value == 42 {
					t.Error("late reading published")
				}
				return nil
			})
		}()
		time.Sleep(4 * time.Second)
		synctest.Wait()
		if got := calls.Load(); !timeoutPublished || got != 1 {
			t.Errorf("timeout published = %t, slow calls = %d, want true and 1", timeoutPublished, got)
		}
		if updates != 4 {
			t.Errorf("got %d updates, want three fast readings and one timeout", updates)
		}
		metrics := c.Snapshot().Metrics
		if metrics[0].Value != nil || metrics[0].SampledAt != nil {
			t.Error("timed-out source should be unavailable")
		}
		checkReading(t, metrics[1], 4)
		time.Sleep(3 * time.Second)
		synctest.Wait()
		checkReading(t, c.Snapshot().Metrics[0], 7)
		cancel()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	})
}
