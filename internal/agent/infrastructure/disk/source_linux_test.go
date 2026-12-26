package disk_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Aralary/vps-monitoring/internal/agent/infrastructure/disk"
)

func TestReadExpiredContext(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 0)
	defer cancel()
	if _, err := disk.New().Read(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline exceeded, got %v", err)
	}
}
