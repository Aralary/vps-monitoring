package cli_test

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/Aralary/vps-monitoring/internal/agent/delivery/cli"
	"github.com/Aralary/vps-monitoring/internal/agent/domain"
)

type feed struct{}

func (feed) Once(ctx context.Context) (domain.Snapshot, error) {
	return domain.Snapshot{}, ctx.Err()
}

func (feed) Run(ctx context.Context, emit func(domain.Snapshot) error) error {
	for range 4 {
		if ctx.Err() != nil {
			return nil
		}
		if err := emit(domain.Snapshot{}); err != nil {
			return err
		}
	}
	return nil
}

func TestStreamLimitDoesNotCancelCaller(t *testing.T) {
	for _, tt := range []struct{ limit, want int }{{0, 4}, {1, 1}, {3, 3}} {
		var out bytes.Buffer
		h := cli.NewHandler(feed{}, &out)
		if err := h.Stream(t.Context(), tt.limit); err != nil {
			t.Fatal(err)
		}
		if got := bytes.Count(out.Bytes(), []byte("\n")); got != tt.want || t.Context().Err() != nil {
			t.Errorf("limit %d: got %d lines and context error %v", tt.limit, got, t.Context().Err())
		}
	}
}

type canceledWriter struct{}

func (canceledWriter) Write([]byte) (int, error) { return 0, context.Canceled }

func TestOnceDistinguishesCancellationFromWriteFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	h := cli.NewHandler(feed{}, canceledWriter{})
	if err := h.Once(ctx); err != nil {
		t.Fatal(err)
	}
	if err := h.Once(t.Context()); err == nil || errors.Is(err, context.Canceled) {
		t.Fatalf("expected a sanitized write error, got %v", err)
	}
}
