package xray_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Aralary/vps-monitoring/internal/agent/domain"
	"github.com/Aralary/vps-monitoring/internal/agent/usecase/xray"
)

func TestOnceSharesOneSampleAndExpiresEachReading(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now().UTC()
		names := []string{"Клён"}
		m, err := xray.New(func(context.Context) (domain.Online, error) {
			time.Sleep(time.Second)
			return domain.Online{Aliases: names, UnlabeledCount: 1}, nil
		}, func(context.Context) (int, error) {
			time.Sleep(2 * time.Second)
			return 0, nil
		}, 2*time.Second, 3*time.Second, false)
		if err != nil {
			t.Fatal(err)
		}
		if err := m.Once(t.Context()); err != nil {
			t.Fatal(err)
		}
		<-m.Ready()
		m.Wait()
		if time.Since(start) != 2*time.Second {
			t.Fatal("sources should run concurrently")
		}
		names[0] = "changed"
		s := m.Snapshot()
		o, ok := m.Online()
		if !ok || o.Count() != 2 || o.Aliases[0] != "Клён" || o.SampledAt != start.Add(time.Second) ||
			s.OnlineAccounts == nil || *s.OnlineAccounts != o.Count() ||
			s.AccountsSampledAt == nil || *s.AccountsSampledAt != o.SampledAt ||
			s.EstablishedTCP == nil || *s.EstablishedTCP != 0 {
			t.Fatal("aggregate readings and list must agree, including UTC timestamp")
		}
		*s.EstablishedTCP = 123
		*s.OnlineAccounts = 123
		*s.AccountsSampledAt = time.Time{}
		o.Aliases[0] = "changed"
		s = m.Snapshot()
		o, ok = m.Online()
		if !ok || o.Aliases[0] != "Клён" || *s.OnlineAccounts != 2 || *s.EstablishedTCP != 0 || *s.AccountsSampledAt != o.SampledAt {
			t.Fatal("caller mutation changed cached data")
		}
		time.Sleep(29 * time.Second)
		if s := m.Snapshot(); s.EstablishedTCP != nil || s.OnlineAccounts == nil {
			t.Fatal("TCP should expire independently while 30-second account sample is still fresh")
		}
		time.Sleep(time.Nanosecond)
		if s := m.Snapshot(); s.OnlineAccounts != nil || s.AccountsSampledAt == nil || *s.AccountsSampledAt != o.SampledAt {
			t.Fatal("expired accounts should retain their last success time only")
		}
		if o, ok := m.Online(); ok || o.Count() != 0 {
			t.Fatal("expired account list exposed")
		}
		if err := m.Run(t.Context()); err == nil {
			t.Fatal("monitor restarted")
		}
	})
}

func TestWaitForFirstUser(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		read := func(context.Context) (domain.Online, error) {
			switch time.Since(start) {
			case 10 * time.Second, 40 * time.Second:
				return domain.Online{UnlabeledCount: 1}, errors.New("failed sample")
			case 30 * time.Second:
				return domain.Online{UnlabeledCount: 1}, nil
			}
			return domain.Online{Aliases: []string{}}, nil
		}
		m, err := xray.New(read, func(context.Context) (int, error) { return 2, nil }, time.Second, time.Second, true)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan error, 1)
		go func() { done <- m.Run(ctx) }()
		<-m.Ready()
		for i, want := range []int{-1, -1, -1, 1, -1, 0} {
			if i > 0 {
				time.Sleep(10 * time.Second)
				synctest.Wait()
			}
			s := m.Snapshot()
			o, ok := m.Online()
			if s.EstablishedTCP == nil || *s.EstablishedTCP != 2 {
				t.Fatal("waiting for a user affected TCP")
			}
			if want < 0 {
				if ok || s.OnlineAccounts != nil || (i < 3 && s.AccountsSampledAt != nil) {
					t.Fatalf("premature or failed reading exposed at step %d", i)
				}
			} else if !ok || o.Count() != want || s.OnlineAccounts == nil || *s.OnlineAccounts != want {
				t.Fatalf("missing valid reading at step %d", i)
			}
		}
		cancel()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		m.Wait()
		for _, waiting := range []bool{true, false} {
			fresh, err := xray.New(read, nil, time.Second, time.Second, waiting)
			if err != nil || fresh.Once(t.Context()) != nil {
				t.Fatal("fresh monitor failed")
			}
			_, ok := fresh.Online()
			if ok == waiting {
				t.Fatal("only preconfirmed statistics should publish an initial zero")
			}
		}
	})
}

func TestIndependentFailuresAndRecovery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now().UTC()
		failed := errors.New("synthetic failure")
		m, err := xray.New(func(context.Context) (domain.Online, error) {
			switch time.Since(start) {
			case 0:
				return domain.Online{Aliases: []string{"Клён"}}, nil
			case 10 * time.Second:
				return domain.Online{Aliases: []string{"ignored"}}, failed
			default:
				return domain.Online{Aliases: []string{}}, nil
			}
		}, func(context.Context) (int, error) {
			if time.Since(start) == 2*time.Second {
				return 99, failed
			}
			return int(time.Since(start).Seconds()), nil
		}, 2*time.Second, time.Second, false)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan error, 1)
		go func() { done <- m.Run(ctx) }()
		<-m.Ready()
		time.Sleep(2 * time.Second)
		synctest.Wait()
		if s := m.Snapshot(); s.EstablishedTCP != nil || s.OnlineAccounts == nil || *s.OnlineAccounts != 1 {
			t.Error("TCP failure should leave accounts untouched")
		}
		time.Sleep(8 * time.Second)
		synctest.Wait()
		s := m.Snapshot()
		if s.EstablishedTCP == nil || *s.EstablishedTCP != 10 || s.OnlineAccounts != nil ||
			s.AccountsSampledAt == nil || *s.AccountsSampledAt != start {
			t.Error("account failure should leave TCP and last successful time untouched")
		}
		if o, ok := m.Online(); ok || o.Count() != 0 {
			t.Error("failed attempt exposed stale aliases")
		}
		time.Sleep(10 * time.Second)
		synctest.Wait()
		s = m.Snapshot()
		o, ok := m.Online()
		if !ok || o.Count() != 0 || s.OnlineAccounts == nil || *s.OnlineAccounts != 0 ||
			s.AccountsSampledAt == nil || *s.AccountsSampledAt != start.Add(20*time.Second) {
			t.Error("missing valid zero after recovery")
		}
		cancel()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		m.Wait()
	})
}

func TestTimeoutDoesNotOverlapOrPublishLateResults(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		calls := 0
		m, err := xray.New(func(context.Context) (domain.Online, error) {
			calls++
			time.Sleep(25 * time.Second) // Deliberately ignore cancellation.
			return domain.Online{UnlabeledCount: 1}, nil
		}, func(context.Context) (int, error) {
			return int(time.Since(start).Seconds()), nil
		}, 2*time.Second, time.Second, false)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan error, 1)
		go func() { done <- m.Run(ctx) }()
		<-m.Ready()
		if time.Since(start) != time.Second {
			t.Error("Ready should wait for the first timeout")
		}
		time.Sleep(20 * time.Second)
		synctest.Wait()
		s := m.Snapshot()
		if calls != 1 || s.AccountsSampledAt != nil || s.EstablishedTCP == nil || *s.EstablishedTCP != 20 {
			t.Error("slow calls overlapped or blocked another source")
		}
		cancel()
		if err := <-done; err != nil || time.Since(start) != 21*time.Second {
			t.Fatal("Run did not stop on cancellation")
		}
		m.Wait()
		if time.Since(start) != 25*time.Second || m.Snapshot().OnlineAccounts != nil {
			t.Fatal("Wait must join the late call without publishing its result")
		}
	})
}

func TestDisabledAndCanceledSources(t *testing.T) {
	for _, disabled := range []bool{false, true} {
		var read func(context.Context) (int, error)
		if !disabled {
			read = func(context.Context) (int, error) {
				t.Error("canceled context should prevent a read")
				return 0, nil
			}
		}
		m, err := xray.New(nil, read, time.Second, time.Second, false)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		if !disabled {
			cancel()
		}
		done := make(chan error, 1)
		go func() { done <- m.Run(ctx) }()
		<-m.Ready()
		cancel()
		if err := <-done; err != nil || m.Snapshot() != (domain.Xray{}) {
			t.Error("missing readings must remain unavailable")
		}
		m.Wait()
	}
}
