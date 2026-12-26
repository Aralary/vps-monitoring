package usecase_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Aralary/vps-monitoring/internal/client/domain"
	"github.com/Aralary/vps-monitoring/internal/client/usecase"
)

type readFunc func(context.Context, domain.Server, bool) domain.Result

func (f readFunc) Read(ctx context.Context, s domain.Server, list bool) domain.Result {
	return f(ctx, s, list)
}

func TestIndependentBackoffAndRecovery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		read := readFunc(func(ctx context.Context, s domain.Server, list bool) domain.Result {
			if list {
				t.Error("poll requested private list")
			}
			if s.ID == "blocked" {
				<-ctx.Done()
				return s.Result(domain.Offline)
			}
			if s.ID == "retry" && time.Since(start) < 5*time.Second {
				return s.Result(domain.Offline)
			}
			return s.Result(domain.OK)
		})
		ctx, cancel := context.WithTimeout(t.Context(), 7500*time.Millisecond)
		defer cancel()
		m := usecase.New([]domain.Server{{ID: "fast"}, {ID: "blocked"}, {ID: "retry"}}, read)
		counts := map[string]int{}
		if err := m.Stream(ctx, time.Second, func(r domain.Result) error { counts[r.ID]++; return nil }); err != nil {
			t.Fatal(err)
		}
		if counts["fast"] != 8 || counts["retry"] != 4 || counts["blocked"] != 0 {
			t.Fatalf("unexpected cadence: %v", counts)
		}
	})
}
