package domain_test

import (
	"math"
	"testing"
	"time"

	"github.com/Aralary/vps-monitoring/internal/agent/domain"
)

func TestDescriptorValidate(t *testing.T) {
	for _, tt := range []struct {
		id, label, unit string
		view            domain.View
		valid           bool
	}{
		{"agent.uptime_seconds", "Uptime", "s", domain.Number, true},
		{"cpu0.load", "CPU", "%", domain.Bar, true},
		{"traffic", "Traffic", "B/s", domain.Sparkline, true},
		{"cpu..load", "CPU", "%", domain.Bar, false},
		{"cpu.0", "CPU", "%", domain.Bar, false},
		{"cpu", "  ", "%", domain.Bar, false},
		{"cpu", "CPU", "s", domain.Bar, false},
		{"cpu", "CPU", "%", "unknown", false},
	} {
		d := domain.Descriptor{ID: tt.id, Label: tt.label, Unit: tt.unit, View: tt.view}
		if err := d.Validate(); (err == nil) != tt.valid {
			t.Errorf("%+v: got %v, want valid=%t", d, err, tt.valid)
		}
	}
}

func TestMetricUpdate(t *testing.T) {
	at := time.Unix(100, 0).UTC()
	m := domain.Metric{Descriptor: domain.Descriptor{ID: "cpu", Unit: "%"}}
	m.Update(nil, at)
	if m.Value != nil || m.SampledAt != nil {
		t.Fatal("missing initial reading should leave both fields unset")
	}
	for _, values := range []map[string]float64{
		{"other": 1}, {"cpu": math.NaN()}, {"cpu": math.Inf(-1)}, {"cpu": -1}, {"cpu": 101},
	} {
		m.Update(map[string]float64{"cpu": 100}, at)
		m.Update(values, at.Add(time.Second))
		if m.Value != nil || m.SampledAt == nil || *m.SampledAt != at {
			t.Errorf("invalid reading %v should clear only the value", values)
		}
	}
	later := at.Add(2 * time.Second)
	m.Update(map[string]float64{"cpu": 0}, later)
	if m.Value == nil || *m.Value != 0 || m.SampledAt == nil || *m.SampledAt != later {
		t.Fatal("zero should be a successful reading")
	}
}

func TestSnapshotClone(t *testing.T) {
	at := time.Unix(100, 0).UTC()
	m := domain.Metric{Descriptor: domain.Descriptor{ID: "test"}}
	m.Update(map[string]float64{"test": 120}, at)
	s := domain.Snapshot{SampledAt: at, Metrics: []domain.Metric{m}}
	clone := s.Clone()
	clone.Metrics[0].ID = "changed"
	*clone.Metrics[0].Value = 0
	*clone.Metrics[0].SampledAt = time.Time{}
	got := s.Metrics[0]
	if got.ID != "test" || *got.Value != 120 || *got.SampledAt != at {
		t.Fatal("mutating the clone changed the original metric")
	}
}
