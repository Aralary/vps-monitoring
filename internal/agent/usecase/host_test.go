package usecase_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Aralary/vps-monitoring/internal/agent/domain"
	"github.com/Aralary/vps-monitoring/internal/agent/usecase"
	"github.com/Aralary/vps-monitoring/internal/agent/usecase/xray"
)

func TestHostIndependentSchedules(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		system, err := usecase.NewSystem(2*time.Second, time.Second, hostSources())
		if err != nil {
			t.Fatal(err)
		}
		calls := 0
		stats, err := xray.New(func(context.Context) (domain.Online, error) {
			calls++
			time.Sleep(500 * time.Millisecond)
			return domain.Online{Aliases: []string{"demo"}, UnlabeledCount: 1}, nil
		}, func(context.Context) (int, error) { return 0, nil }, 2*time.Second, time.Second, false)
		if err != nil {
			t.Fatal(err)
		}
		h := usecase.NewHost(system, stats)
		ctx, cancel := context.WithTimeout(t.Context(), 11*time.Second)
		defer cancel()
		frames := 0
		err = h.Run(ctx, func(s domain.Snapshot) error {
			frames++
			if s.Xray == nil || s.Xray.OnlineAccounts == nil || *s.Xray.OnlineAccounts != 2 || s.Xray.EstablishedTCP == nil || *s.Xray.EstablishedTCP != 0 {
				t.Fatal("missing counts")
			}
			c := s.Clone()
			*c.Xray.OnlineAccounts = 0
			if *s.Xray.OnlineAccounts != 2 {
				t.Fatal("shared pointers")
			}
			return nil
		})
		h.Wait()
		o, ok := h.Online()
		if err != nil || frames != 6 || calls != 2 || !ok || o.Count() != 2 || o.SampledAt.Sub(start) != 10500*time.Millisecond {
			t.Fatalf("got %d frames, %d account calls, valid=%t, err=%v", frames, calls, ok, err)
		}
	})
}
