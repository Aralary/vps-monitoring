package memory

import (
	"context"
	"errors"
	"testing"
	"testing/fstest"
)

func TestRead(t *testing.T) {
	for _, tt := range []struct {
		name  string
		data  string
		used  uint64
		total uint64
	}{
		{"available rather than free", "MemAvailable:  256 kB\nMemFree: 1 kB\n\nMemTotal:\t1024 kB\n", 768 * 1024, 1024 * 1024},
		{"zero usage", "MemTotal: 512 kB\nMemAvailable: 512 kB", 0, 512 * 1024},
		{"zero available", "MemTotal: 512 kB\nMemAvailable: 0 kB", 512 * 1024, 512 * 1024},
	} {
		source := &Source{proc: fstest.MapFS{"meminfo": {Data: []byte(tt.data)}}}
		used, total, err := source.Read(t.Context())
		if err != nil || used != tt.used || total != tt.total {
			t.Errorf("%s: got %d/%d, %v, want %d/%d", tt.name, used, total, err, tt.used, tt.total)
		}
	}
}

func TestReadInvalid(t *testing.T) {
	for name, data := range map[string]string{
		"missing file":      "",
		"missing total":     "MemAvailable: 1 kB",
		"missing available": "MemTotal: 2 kB\nMemFree: 1 kB",
		"zero total":        "MemTotal: 0 kB\nMemAvailable: 0 kB",
		"inconsistent":      "MemTotal: 2 kB\nMemAvailable: 3 kB",
		"invalid unit":      "MemTotal: 2 MB\nMemAvailable: 1 kB",
		"malformed":         "MemTotal: 2 kB\nMemAvailable: -1 kB",
		"truncated":         "MemTotal: 2 kB\nMemAvailable:",
		"duplicate":         "MemTotal: 2 kB\nMemAvailable: 1 kB\nMemTotal: 3 kB",
		"overflow":          "MemTotal: 18014398509481984 kB\nMemAvailable: 1 kB",
	} {
		proc := fstest.MapFS{}
		if data != "" {
			proc["meminfo"] = &fstest.MapFile{Data: []byte(data)}
		}
		source := &Source{proc: proc}
		if _, _, err := source.Read(t.Context()); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}

func TestReadCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := New().Read(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}
