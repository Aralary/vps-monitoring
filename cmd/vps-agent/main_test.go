package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestSnapshots(t *testing.T) {
	for _, tt := range []struct {
		name string
		args []string
		want int
	}{
		{"once", []string{"-once"}, 1},
		{"default interval", nil, 2},
		{"custom interval", []string{"-interval=1s", "-timeout=3s"}, 3},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), 2500*time.Millisecond)
				defer cancel()
				var out, diag bytes.Buffer
				if code := run(ctx, tt.args, &out, &diag); code != 0 || diag.Len() != 0 {
					t.Fatalf("exit %d, stderr %q", code, diag.String())
				}
				if tt.want == 1 && ctx.Err() != nil {
					t.Fatal("-once did not exit on its own")
				}
				if bytes.Count(out.Bytes(), []byte("\n")) != tt.want {
					t.Fatalf("want %d JSON lines, got %q", tt.want, out.String())
				}
				for line := range strings.Lines(out.String()) {
					checkSnapshot(t, line)
				}
			})
		})
	}
}

func checkSnapshot(t *testing.T, line string) {
	t.Helper()
	var snapshot struct {
		Metrics []struct {
			ID        string     `json:"id"`
			Value     *float64   `json:"value"`
			SampledAt *time.Time `json:"sampled_at"`
		} `json:"extra_metrics"`
	}
	if err := json.Unmarshal([]byte(line), &snapshot); err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Metrics) != 1 {
		t.Fatalf("expected one uptime metric in %s", line)
	}
	m := snapshot.Metrics[0]
	if m.ID != "agent.uptime_seconds" || m.Value == nil || *m.Value < 0 || m.SampledAt == nil {
		t.Fatalf("unexpected metric in %s", line)
	}
}

func TestHelp(t *testing.T) {
	var out, diag bytes.Buffer
	if code := run(t.Context(), []string{"-help"}, &out, &diag); code != 0 || diag.Len() != 0 {
		t.Fatalf("exit %d, stderr %q", code, diag.String())
	}
	for _, option := range []string{"-once", "-interval", "-timeout"} {
		if !strings.Contains(out.String(), option) {
			t.Errorf("missing %s in help", option)
		}
	}
}

func TestInvalidArguments(t *testing.T) {
	for _, arg := range []string{"-interval=0", "-timeout=-1s", "-timeout=private", "-private", "private"} {
		var out, diag bytes.Buffer
		code := run(t.Context(), []string{"-once", arg}, &out, &diag)
		if code != 2 || out.Len() != 0 || diag.Len() == 0 || strings.Contains(diag.String(), "private") {
			t.Errorf("argument %q: exit %d, stdout %q, stderr %q", arg, code, out.String(), diag.String())
		}
	}
}

type failedWriter struct{}

func (failedWriter) Write([]byte) (int, error) {
	return 0, errors.New("private output path")
}

func TestOutputFailure(t *testing.T) {
	var diag bytes.Buffer
	code := run(t.Context(), []string{"-once"}, failedWriter{}, &diag)
	if code != 1 || diag.Len() == 0 || strings.Contains(diag.String(), "private") {
		t.Fatalf("exit %d, stderr %q", code, diag.String())
	}
}
