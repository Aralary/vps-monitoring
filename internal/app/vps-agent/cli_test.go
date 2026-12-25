package vpsagent_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Aralary/vps-monitoring/internal/app/vps-agent"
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
		{"limited series", []string{"-interval=250ms", "-count=3"}, 3},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), 2500*time.Millisecond)
				defer cancel()
				cfg, err := vpsagent.ParseFlags(tt.args, io.Discard)
				if err != nil {
					t.Fatal(err)
				}
				var out bytes.Buffer
				if err := vpsagent.Run(ctx, cfg, &out); err != nil {
					t.Fatal(err)
				}
				if (cfg.Once || cfg.Count > 0) && ctx.Err() != nil {
					t.Fatal("bounded collection did not exit on its own")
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
	var out bytes.Buffer
	_, err := vpsagent.ParseFlags([]string{"-config", "private", "-help"}, &out)
	if !errors.Is(err, flag.ErrHelp) || strings.Contains(out.String(), "private") {
		t.Fatal("expected help without loading or printing the config path")
	}
	for _, option := range []string{"-config", "-once", "-count", "-interval", "-timeout", "-shutdown-timeout"} {
		if !strings.Contains(out.String(), option) {
			t.Errorf("missing %s in help", option)
		}
	}
}

func TestInvalidArguments(t *testing.T) {
	for _, arg := range []string{
		"-interval=0", "-timeout=-1s", "-timeout=private", "-private", "private",
		"-config=", "-count=1", "-count=-1", "-shutdown-timeout=0", "-shutdown-timeout=private",
	} {
		var out bytes.Buffer
		_, err := vpsagent.ParseFlags([]string{"-once", arg}, &out)
		if err == nil || out.Len() != 0 || strings.Contains(err.Error(), "private") {
			t.Errorf("argument %q: stdout %q, error %v", arg, out.String(), err)
		}
	}
}

func TestCanceledBeforeStart(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, once := range []bool{false, true} {
		cfg := vpsagent.Config{Once: once, Interval: time.Second, Timeout: time.Second, ShutdownTimeout: time.Second}
		var out bytes.Buffer
		if err := vpsagent.Run(ctx, cfg, &out); err != nil || out.Len() != 0 {
			t.Errorf("once %t: stdout %q, error %v", once, out.String(), err)
		}
	}
}

type failedWriter struct{ err error }

func (w failedWriter) Write([]byte) (int, error) {
	return 0, w.err
}

func TestOutputFailure(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for _, once := range []bool{false, true} {
		cfg := vpsagent.Config{Once: once, Interval: time.Second, Timeout: time.Second, ShutdownTimeout: time.Second}
		for _, cause := range []error{errors.New("private output path"), context.Canceled} {
			err := vpsagent.Run(ctx, cfg, failedWriter{cause})
			if err == nil || strings.Contains(err.Error(), "private") {
				t.Errorf("once %t, write error %v: got %v", once, cause, err)
			}
		}
	}
}
