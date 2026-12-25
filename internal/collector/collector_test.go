package collector_test

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Aralary/vps-monitoring/internal/collector"
)

type fixedSource struct {
	descriptors []collector.Descriptor
	values      map[string]float64
}

func (s fixedSource) Describe() []collector.Descriptor { return s.descriptors }

func (s fixedSource) Collect(context.Context) (map[string]float64, error) {
	return s.values, nil
}

func fixedModule(s fixedSource) collector.Module {
	return collector.Module{Source: s, Interval: 2 * time.Second, Timeout: time.Second}
}

func TestRegistration(t *testing.T) {
	metric := collector.Descriptor{ID: "test.value", Label: "Test", View: collector.Number}
	module := func(d ...collector.Descriptor) collector.Module {
		return fixedModule(fixedSource{descriptors: d})
	}
	good := module(metric)
	for _, tt := range []struct {
		name    string
		modules []collector.Module
	}{
		{"empty registry", nil},
		{"no source", []collector.Module{{Interval: time.Second, Timeout: time.Second}}},
		{"zero interval", []collector.Module{{Source: good.Source, Timeout: time.Second}}},
		{"negative timeout", []collector.Module{{Source: good.Source, Interval: time.Second, Timeout: -1}}},
		{"no metrics", []collector.Module{module()}},
		{"duplicate in source", []collector.Module{module(metric, metric)}},
		{"duplicate across sources", []collector.Module{good, good}},
		{"invalid ID", []collector.Module{module(collector.Descriptor{ID: "test..x", Label: "Test", View: collector.Number})}},
		{"blank label", []collector.Module{module(collector.Descriptor{ID: "x", Label: " ", View: collector.Number})}},
		{"invalid view", []collector.Module{module(collector.Descriptor{ID: "x", Label: "Test", View: "other"})}},
		{"bar without percent", []collector.Module{module(collector.Descriptor{ID: "x", Label: "Test", View: collector.Bar})}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := collector.New(tt.modules...); err == nil {
				t.Fatal("invalid module configuration accepted")
			}
		})
	}
}

func TestOnceValidatesEachReadingAndProtectsCachedSnapshot(t *testing.T) {
	src := fixedSource{
		descriptors: []collector.Descriptor{
			{ID: "disk.root.used_percent", Label: "Диск", Unit: "%", View: collector.Bar},
			{ID: "missing", Label: "Missing", View: collector.Number},
			{ID: "nan", Label: "NaN", View: collector.Number},
			{ID: "inf", Label: "Inf", View: collector.Sparkline},
			{ID: "high", Label: "High", Unit: "%", View: collector.Bar},
		},
		values: map[string]float64{
			"disk.root.used_percent": 67, "nan": math.NaN(), "inf": math.Inf(1),
			"high": 101, "unregistered": 50,
		},
	}
	c, err := collector.New(fixedModule(src))
	if err != nil {
		t.Fatal(err)
	}
	src.descriptors[0].Label = "changed"
	s, err := c.Once(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(s.ExtraMetrics) != len(src.descriptors) || s.SampledAt.IsZero() || s.SampledAt.Location() != time.UTC {
		t.Fatalf("unexpected snapshot: %+v", s)
	}
	checkReading(t, s.ExtraMetrics[0], 67)
	for _, invalid := range s.ExtraMetrics[1:] {
		if invalid.Value != nil || invalid.SampledAt != nil {
			t.Errorf("expected empty reading for %s", invalid.ID)
		}
	}
	raw, err := json.Marshal(s)
	if err != nil || !strings.Contains(string(raw), `"value":null,"sampled_at":null`) || strings.Contains(string(raw), "unregistered") {
		t.Fatalf("invalid JSON snapshot %s: %v", raw, err)
	}
	s.ExtraMetrics[0].ID = "changed"
	*s.ExtraMetrics[0].Value = -1
	*s.ExtraMetrics[0].SampledAt = time.Time{}
	got := c.Snapshot().ExtraMetrics[0]
	if got.ID != "disk.root.used_percent" || got.Label != "Диск" || got.SampledAt == nil || !got.SampledAt.Equal(s.SampledAt) {
		t.Fatalf("cache mutated: %+v", got)
	}
	checkReading(t, got, 67)
}

func TestOnceWaitsForAllModulesWithinIndependentTimeouts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		delayed := func(id string, delay time.Duration) collector.Module {
			return scheduled(id, time.Second, func() (float64, error) {
				time.Sleep(delay)
				return 10, nil
			})
		}
		c, err := collector.New(delayed("late", 2*time.Second), delayed("fast", time.Second/2))
		if err != nil {
			t.Fatal(err)
		}
		s, err := c.Once(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if time.Since(start) != time.Second || s.ExtraMetrics[0].Value != nil {
			t.Fatal("expected a timeout at one second")
		}
		checkReading(t, s.ExtraMetrics[1], 10)
		time.Sleep(2 * time.Second)
		if c.Snapshot().ExtraMetrics[0].Value != nil {
			t.Fatal("late result changed the snapshot")
		}
	})
}

func TestCancelledAndRepeatedStart(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	c, err := collector.New(scheduled("test", time.Second, func() (float64, error) {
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
