package uptime_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Aralary/vps-monitoring/internal/agent/infrastructure/uptime"
)

func TestAgentUptimeUsesWholeSeconds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		source := uptime.New()
		time.Sleep(3500 * time.Millisecond)
		got, err := source.Collect(t.Context())
		if err != nil || got["agent.uptime_seconds"] != 3 {
			t.Fatalf("expected 3 seconds, got %v, %v", got, err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := source.Collect(ctx); !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancellation, got %v", err)
		}
	})
}
