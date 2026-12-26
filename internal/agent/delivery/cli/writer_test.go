package cli_test

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/Aralary/vps-monitoring/internal/agent/delivery/cli"
	"github.com/Aralary/vps-monitoring/internal/agent/domain"
)

func TestWriterJSONLines(t *testing.T) {
	at := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	zero := 0.0
	s := domain.Snapshot{
		SampledAt: at.Add(time.Second),
		Metrics: []domain.Metric{
			{
				Descriptor: domain.Descriptor{ID: "a", Label: "Ноль", Unit: "%", View: domain.Bar},
				Value:      &zero, SampledAt: &at,
			},
			{Descriptor: domain.Descriptor{ID: "b", Label: "Пропуск", Unit: "s", View: domain.Number}},
		},
	}
	const line = `{"sampled_at":"2026-01-01T10:00:01Z","extra_metrics":[` +
		`{"id":"a","label":"Ноль","unit":"%","view":"bar","value":0,"sampled_at":"2026-01-01T10:00:00Z"},` +
		`{"id":"b","label":"Пропуск","unit":"s","view":"number","value":null,"sampled_at":null}]}` + "\n"
	var out bytes.Buffer
	writer := cli.NewWriter(&out)
	for range 2 {
		if err := writer.Write(s); err != nil {
			t.Fatal(err)
		}
	}
	if got := out.String(); got != line+line {
		t.Fatalf("unexpected JSON lines: %q", got)
	}
}

func TestWriterSystemFields(t *testing.T) {
	zero, cpu, rx := 0.0, 12.5, 15.75
	for _, tt := range []struct {
		name   string
		system domain.System
		fields string
	}{
		{
			name:   "no readings",
			fields: `"cpu_percent":null,"memory":null,"network":null`,
		},
		{
			name: "first sample",
			system: domain.System{
				Memory:  &domain.Memory{UsedBytes: 1536, TotalBytes: 4096},
				Network: &domain.Network{Interface: "demo0", State: "up"},
			},
			fields: `"cpu_percent":null,"memory":{"used_bytes":1536,"total_bytes":4096,"used_percent":37.5},` +
				`"network":{"interface":"demo0","state":"up","rx_bytes_per_sec":null,"tx_bytes_per_sec":null}`,
		},
		{
			name: "measured zero and missing fields",
			system: domain.System{
				CPUPercent: &zero,
				Memory:     &domain.Memory{TotalBytes: 4096},
				Network:    &domain.Network{RXBytesPerSec: &zero},
			},
			fields: `"cpu_percent":0,"memory":{"used_bytes":0,"total_bytes":4096,"used_percent":0},` +
				`"network":{"interface":null,"state":null,"rx_bytes_per_sec":0,"tx_bytes_per_sec":null}`,
		},
		{
			name: "different transfer rates",
			system: domain.System{
				CPUPercent: &cpu,
				Network:    &domain.Network{Interface: "demo1", RXBytesPerSec: &rx, TXBytesPerSec: &zero},
			},
			fields: `"cpu_percent":12.5,"memory":null,` +
				`"network":{"interface":"demo1","state":null,"rx_bytes_per_sec":15.75,"tx_bytes_per_sec":0}`,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			s := domain.Snapshot{SampledAt: time.Unix(0, 0).UTC(), System: &tt.system, Metrics: []domain.Metric{}}
			if err := cli.NewWriter(&out).Write(s); err != nil {
				t.Fatal(err)
			}
			want := `{"sampled_at":"1970-01-01T00:00:00Z",` + tt.fields + `,"extra_metrics":[]}` + "\n"
			if got := out.String(); got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		})
	}
}

type failedOutput struct{}

func (failedOutput) Write([]byte) (int, error) {
	return 0, errors.New("private output path")
}

func TestWriterHidesOutputDetails(t *testing.T) {
	err := cli.NewWriter(failedOutput{}).Write(domain.Snapshot{})
	if err == nil || err.Error() != "не удалось вывести снимок метрик" {
		t.Fatalf("unexpected output error: %v", err)
	}
}
