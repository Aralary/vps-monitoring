package usecase_test

import (
	"context"
	"errors"
	"math"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Aralary/vps-monitoring/internal/agent/domain"
	"github.com/Aralary/vps-monitoring/internal/agent/usecase"
)

type fixedSource struct {
	descriptors []domain.Descriptor
	values      map[string]float64
}

func (s fixedSource) Describe() []domain.Descriptor { return s.descriptors }

func (s fixedSource) Collect(context.Context) (map[string]float64, error) {
	return s.values, nil
}

func fixedModule(s fixedSource) usecase.Module {
	return usecase.Module{Source: s, Interval: 2 * time.Second, Timeout: time.Second}
}

func TestRegistration(t *testing.T) {
	metric := domain.Descriptor{ID: "test.value", Label: "Test", View: domain.Number}
	module := func(d ...domain.Descriptor) usecase.Module {
		return fixedModule(fixedSource{descriptors: d})
	}
	good := module(metric)
	for _, tt := range []struct {
		name    string
		modules []usecase.Module
	}{
		{"empty registry", nil},
		{"no source", []usecase.Module{{Interval: time.Second, Timeout: time.Second}}},
		{"zero interval", []usecase.Module{{Source: good.Source, Timeout: time.Second}}},
		{"negative timeout", []usecase.Module{{Source: good.Source, Interval: time.Second, Timeout: -1}}},
		{"no metrics", []usecase.Module{module()}},
		{"duplicate in source", []usecase.Module{module(metric, metric)}},
		{"duplicate across sources", []usecase.Module{good, good}},
		{"invalid ID", []usecase.Module{module(domain.Descriptor{ID: "test..x", Label: "Test", View: domain.Number})}},
		{"blank label", []usecase.Module{module(domain.Descriptor{ID: "x", Label: " ", View: domain.Number})}},
		{"invalid view", []usecase.Module{module(domain.Descriptor{ID: "x", Label: "Test", View: "other"})}},
		{"bar without percent", []usecase.Module{module(domain.Descriptor{ID: "x", Label: "Test", View: domain.Bar})}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := usecase.New(tt.modules...); err == nil {
				t.Fatal("invalid module configuration accepted")
			}
		})
	}
}

func TestOnceValidatesEachReadingAndProtectsCachedSnapshot(t *testing.T) {
	src := fixedSource{
		descriptors: []domain.Descriptor{
			{ID: "disk.root.used_percent", Label: "Диск", Unit: "%", View: domain.Bar},
			{ID: "missing", Label: "Missing", View: domain.Number},
			{ID: "nan", Label: "NaN", View: domain.Number},
			{ID: "inf", Label: "Inf", View: domain.Sparkline},
			{ID: "high", Label: "High", Unit: "%", View: domain.Bar},
		},
		values: map[string]float64{
			"disk.root.used_percent": 67, "nan": math.NaN(), "inf": math.Inf(1),
			"high": 101, "unregistered": 50,
		},
	}
	c, err := usecase.New(fixedModule(src))
	if err != nil {
		t.Fatal(err)
	}
	src.descriptors[0].Label = "changed"
	s, err := c.Once(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Metrics) != len(src.descriptors) || s.SampledAt.IsZero() || s.SampledAt.Location() != time.UTC {
		t.Fatalf("unexpected snapshot: %+v", s)
	}
	checkReading(t, s.Metrics[0], 67)
	for _, invalid := range s.Metrics[1:] {
		if invalid.Value != nil || invalid.SampledAt != nil {
			t.Errorf("expected empty reading for %s", invalid.ID)
		}
	}

	s.Metrics[0].ID = "changed"
	*s.Metrics[0].Value = -1
	*s.Metrics[0].SampledAt = time.Time{}
	got := c.Snapshot().Metrics[0]
	if got.ID != "disk.root.used_percent" || got.Label != "Диск" || got.SampledAt == nil || !got.SampledAt.Equal(s.SampledAt) {
		t.Fatalf("cache mutated: %+v", got)
	}
	checkReading(t, got, 67)
}

func TestOnceWaitsForAllModulesWithinIndependentTimeouts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		delayed := func(id string, delay time.Duration) usecase.Module {
			return scheduled(id, time.Second, func() (float64, error) {
				time.Sleep(delay)
				return 10, nil
			})
		}
		c, err := usecase.New(delayed("late", 2*time.Second), delayed("fast", time.Second/2))
		if err != nil {
			t.Fatal(err)
		}
		s, err := c.Once(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if time.Since(start) != time.Second || s.Metrics[0].Value != nil {
			t.Fatal("expected a timeout at one second")
		}
		checkReading(t, s.Metrics[1], 10)
		time.Sleep(2 * time.Second)
		if c.Snapshot().Metrics[0].Value != nil {
			t.Fatal("late result changed the snapshot")
		}
	})
}

func TestCancelledAndRepeatedStart(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	c, err := usecase.New(scheduled("test", time.Second, func() (float64, error) {
		t.Error("cancelled collector called source")
		return 0, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Once(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	if err := c.Run(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.Run(ctx, nil); err == nil {
		t.Fatal("second Run should fail")
	}
	if _, err := c.Once(t.Context()); err == nil {
		t.Fatal("Once after Run should fail")
	}
}
