package usecase

import (
	"testing"
	"time"

	"github.com/Aralary/vps-monitoring/internal/agent/domain"
)

func TestPublishAfterClockCorrection(t *testing.T) {
	c := &Collector{groups: []group{{}}}
	c.latest.System = &domain.System{}
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	c.publish([]reading{{at: now.Add(time.Hour), apply: setCPU(nil)}})
	c.publish([]reading{
		{at: now, apply: setCPU(nil)},
		{at: now.Add(-time.Millisecond), apply: setCPU(nil)},
	})
	if got := c.Snapshot().SampledAt; !got.Equal(now) {
		t.Fatalf("snapshot time = %v, want end of current round %v", got, now)
	}
}

func TestIndependentGroupsKeepLatestTimeUnlessClockMovesBack(t *testing.T) {
	c := &Collector{groups: []group{{}, {}}}
	c.latest.System = &domain.System{}
	now := time.Now().UTC()
	for _, step := range []struct{ at, want time.Time }{
		{now, now},
		{now.Add(-time.Millisecond), now},
		{now.Add(time.Hour), now.Add(time.Hour)},
		{now, now},
	} {
		c.publish([]reading{{at: step.at, apply: setCPU(nil)}})
		if got := c.Snapshot().SampledAt; !got.Equal(step.want) {
			t.Fatalf("snapshot time = %v, want %v", got, step.want)
		}
	}
}
