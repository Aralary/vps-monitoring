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
