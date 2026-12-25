package vpsagent

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Aralary/vps-monitoring/internal/collector"
)

type slowCleanup struct{}

func (slowCleanup) Describe() []collector.Descriptor {
	return []collector.Descriptor{{ID: "slow", Label: "Slow", View: collector.Number}}
}

func (slowCleanup) Collect(ctx context.Context) (map[string]float64, error) {
	<-ctx.Done()
	time.Sleep(2 * time.Second)
	return nil, ctx.Err()
}

func TestShutdownSharesDeadlineAcrossOutputAndSources(t *testing.T) {
	for _, tt := range []struct {
		name        string
		budget      time.Duration
		wantElapsed time.Duration
		wantErr     error
	}{
		{"finish cleanup", 3 * time.Second, 2 * time.Second, nil},
		{"timeout during cleanup", 1500 * time.Millisecond, 1500 * time.Millisecond, errShutdownTimeout},
		{"timeout during write", 500 * time.Millisecond, 500 * time.Millisecond, errShutdownTimeout},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				c, err := collector.New(collector.Module{
					Source: slowCleanup{}, Interval: time.Minute, Timeout: time.Second,
				})
				if err != nil {
					t.Fatal(err)
				}
				a := agent{collector: c, cfg: Config{Once: true, ShutdownTimeout: tt.budget}}
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				start := time.Now()
				err = a.run(ctx, func(collector.Snapshot) error {
					// The measurement has timed out. Its cleanup overlaps this write.
					cancel()
					time.Sleep(time.Second)
					return nil
				})
				elapsed := time.Since(start) - time.Second // Exclude the measurement.
				if !errors.Is(err, tt.wantErr) || elapsed != tt.wantElapsed {
					t.Fatalf("shutdown took %v, error %v", elapsed, err)
				}
				// Let the simulated late writer and source finish before leaving the test.
				time.Sleep(2 * time.Second)
			})
		})
	}
}
