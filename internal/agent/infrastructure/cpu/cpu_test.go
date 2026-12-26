package cpu

import (
	"context"
	"errors"
	"testing"
	"testing/fstest"
)

func TestReadConsecutiveSamples(t *testing.T) {
	proc := fstest.MapFS{}
	source := &Source{proc: proc}
	for _, tt := range []struct {
		name string
		data string
		want float64
		ok   bool
	}{
		{"first sample", "cpu 100 200 300 400 500 600 700 800 0 0", 0, false},
		// 21 busy ticks out of 40. Guest columns and per-core rows must be ignored.
		{"aggregate", "cpu  101 202 303 410 509 604 705 806 1 2\ncpu0 123\n", 52.5, true},
		{"idle and iowait", "cpu 101 202 303 411 510 604 705 806", 0, true},
		{"no progress", "cpu 101 202 303 411 510 604 705 806", 0, false},
		{"fully busy", "cpu 102 202 303 411 510 604 705 806", 100, true},
		{"iowait decreased", "cpu 120 202 303 411 509 604 705 806", 0, false},
		{"after reset", "cpu 121 202 303 412 509 604 705 806", 50, true},
		{"unavailable", "", 0, false},
		{"new baseline", "cpu 9007199254740992 0 0 0 0 0 0 0", 0, false},
		{"large counters", "cpu 9007199254740993 0 0 3 0 0 0 0", 25, true},
	} {
		if tt.data == "" {
			delete(proc, "stat")
		} else {
			proc["stat"] = &fstest.MapFile{Data: []byte(tt.data)}
		}
		got, err := source.Read(t.Context())
		if (err == nil) != tt.ok || got != tt.want {
			t.Errorf("%s: got %g, %v, want %g, valid=%t", tt.name, got, err, tt.want, tt.ok)
		}
	}
}

func TestReadMalformedCounters(t *testing.T) {
	for _, data := range []string{
		"", "cpu0 1 2 3 4 5 6 7 8", "cpu 1 2 3 4 5 6 7",
		"cpu 1 2 3 -1 5 6 7 8", "cpu 1 2 3 4 5 6 7 bad", "cpu 1 2 3 4 5 6 7 18446744073709551616",
	} {
		proc := fstest.MapFS{"stat": {Data: []byte(data)}}
		if _, err := readCounters(proc); err == nil {
			t.Errorf("accepted malformed counters %q", data)
		}
	}
}

func TestReadCanceled(t *testing.T) {
	proc := fstest.MapFS{"stat": {Data: []byte("cpu 10 0 0 0 0 0 0 0")}}
	s := &Source{proc: proc}
	if _, err := s.Read(t.Context()); err == nil {
		t.Fatal("expected an initial baseline")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.Read(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	proc["stat"].Data = []byte("cpu 20 0 0 0 0 0 0 0")
	if _, err := s.Read(t.Context()); err == nil {
		t.Fatal("cancellation must invalidate the previous counters")
	}
}
