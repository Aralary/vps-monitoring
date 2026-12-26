package usecase_test

import (
	"context"
	"errors"
	"math"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Aralary/vps-monitoring/internal/agent/domain"
	"github.com/Aralary/vps-monitoring/internal/agent/usecase"
)

func hostSources() usecase.SystemSources {
	return usecase.SystemSources{
		CPU:    func(context.Context) (float64, error) { return 0, nil },
		Memory: func(context.Context) (uint64, uint64, error) { return 1, 4, nil },
		Network: func(context.Context) (*domain.Network, error) {
			rx, tx := 0.0, 5.0
			return &domain.Network{Interface: "demo0", State: "up", RXBytesPerSec: &rx, TXBytesPerSec: &tx}, nil
		},
	}
}

func TestSystemRegistration(t *testing.T) {
	for _, change := range []func(*usecase.SystemSources){
		func(s *usecase.SystemSources) { s.CPU = nil },
		func(s *usecase.SystemSources) { s.Memory = nil },
		func(s *usecase.SystemSources) { s.Network = nil },
	} {
		sources := hostSources()
		change(&sources)
		if _, err := usecase.NewSystem(time.Second, time.Second, sources); err == nil {
			t.Fatal("accepted missing system source")
		}
	}
	if _, err := usecase.NewSystem(time.Second, time.Second, hostSources(), nil); err == nil {
		t.Fatal("accepted nil extra source")
	}
}

func TestSystemSnapshotIsIndependent(t *testing.T) {
	c, err := usecase.NewSystem(time.Second, time.Second, hostSources())
	if err != nil {
		t.Fatal(err)
	}
	s, err := c.Once(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	*s.System.CPUPercent = 100
	s.System.Memory.UsedBytes = 2
	s.System.Network.Interface = "changed"
	*s.System.Network.RXBytesPerSec = 20
	*s.System.Network.TXBytesPerSec = 30
	got := c.Snapshot().System
	if *got.CPUPercent != 0 || got.Memory.UsedPercent() != 25 || got.Network.Interface != "demo0" ||
		*got.Network.RXBytesPerSec != 0 || *got.Network.TXBytesPerSec != 5 {
		t.Fatal("mutating a snapshot changed the cache")
	}
}

func TestInvalidSystemFieldsAreIsolated(t *testing.T) {
	sources := hostSources()
	sources.CPU = func(context.Context) (float64, error) { return math.NaN(), nil }
	sources.Memory = func(context.Context) (uint64, uint64, error) { return 2, 1, nil }
	sources.Network = func(context.Context) (*domain.Network, error) {
		rx, tx := math.Inf(1), 0.0
		return &domain.Network{Interface: "demo0", RXBytesPerSec: &rx, TXBytesPerSec: &tx}, nil
	}
	c, err := usecase.NewSystem(time.Second, time.Second, sources)
	if err != nil {
		t.Fatal(err)
	}
	s, err := c.Once(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	n := s.System.Network
	if s.System.CPUPercent != nil || s.System.Memory != nil || n == nil ||
		n.RXBytesPerSec != nil || n.TXBytesPerSec == nil || *n.TXBytesPerSec != 0 {
		t.Fatal("invalid readings must be missing without losing a valid zero")
	}
}

func TestSystemRoundsIsolateSlowAndFailedSources(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		sources := hostSources()
		var cpuCalls atomic.Int32
		sources.CPU = func(context.Context) (float64, error) {
			if cpuCalls.Add(1) == 1 {
				time.Sleep(3 * time.Second) // Ignore the deadline across a tick.
				return 99, nil
			}
			return 25, nil
		}
		sources.Memory = func(context.Context) (uint64, uint64, error) {
			if time.Since(start) == 2*time.Second {
				return 0, 0, errors.New("unavailable")
			}
			return 1, 2, nil
		}
		extra := scheduled("extra", time.Second, func() (float64, error) {
			return time.Since(start).Seconds(), nil
		})
		c, err := usecase.NewSystem(2*time.Second, time.Second, sources, extra.Source)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		var got []domain.Snapshot
		err = c.Run(ctx, func(s domain.Snapshot) error {
			got = append(got, s)
			return nil
		})
		c.Wait()
		if err != nil || len(got) != 3 || cpuCalls.Load() != 2 {
			t.Fatalf("got %d rounds, %d CPU calls and error %v", len(got), cpuCalls.Load(), err)
		}
		for i, s := range got {
			checkReading(t, s.Metrics[0], float64(2*i))
			if s.System.Network == nil || (s.System.Memory == nil) != (i == 1) {
				t.Fatalf("round %d: unexpected availability", i)
			}
		}
		if got[0].System.CPUPercent != nil || got[1].System.CPUPercent != nil ||
			got[2].System.CPUPercent == nil || *got[2].System.CPUPercent != 25 {
			t.Fatal("expected CPU to recover only after discarding the late reading")
		}
	})
}
