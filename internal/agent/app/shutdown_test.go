package app

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Aralary/vps-monitoring/internal/agent/config"
	"github.com/Aralary/vps-monitoring/internal/agent/domain"
	"github.com/Aralary/vps-monitoring/internal/agent/usecase"
)

type slowCleanup struct{}

func (slowCleanup) Describe() []domain.Descriptor {
	return []domain.Descriptor{{ID: "slow", Label: "Slow", View: domain.Number}}
}

func (slowCleanup) Collect(ctx context.Context) (map[string]float64, error) {
	<-ctx.Done()
	time.Sleep(2 * time.Second)
	return nil, ctx.Err()
}

func TestShutdownPrefersReadyResult(t *testing.T) {
	expired := make(chan time.Time)
	close(expired)
	done := make(chan error, 1)
	if err := waitForShutdown(done, expired); !errors.Is(err, ErrShutdownTimeout) {
		t.Fatalf("unfinished shutdown: got %v", err)
	}
	for _, want := range []error{nil, errors.New("output failed")} {
		// Both cases stay ready at the first select, regardless of scheduling.
		for range 64 {
			done <- want
			if err := waitForShutdown(done, expired); err != want {
				t.Fatalf("finished shutdown: got %v, want %v", err, want)
			}
		}
	}
}

type slowWriter struct{ cancel context.CancelFunc }

func (w slowWriter) Write(p []byte) (int, error) {
	// The measurement has timed out. Its cleanup overlaps this write.
	w.cancel()
	time.Sleep(time.Second)
	return len(p), nil
}

func TestShutdownSharesDeadlineAcrossOutputAndSources(t *testing.T) {
	for _, tt := range []struct {
		name        string
		budget      time.Duration
		wantElapsed time.Duration
		wantErr     error
	}{
		{"finish cleanup", 3 * time.Second, 2 * time.Second, nil},
		{"timeout during cleanup", 1500 * time.Millisecond, 1500 * time.Millisecond, ErrShutdownTimeout},
		{"timeout during write", 500 * time.Millisecond, 500 * time.Millisecond, ErrShutdownTimeout},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				c, err := usecase.New(usecase.Module{
					Source: slowCleanup{}, Interval: time.Minute, Timeout: time.Second,
				})
				if err != nil {
					t.Fatal(err)
				}
				cfg := config.Config{Once: true, ShutdownTimeout: tt.budget}
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				start := time.Now()
				err = runCollector(ctx, cfg, c, slowWriter{cancel})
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
