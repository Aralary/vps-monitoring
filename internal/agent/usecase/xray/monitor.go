// Package xray polls the independent Xray account and TCP sources.
package xray

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Aralary/vps-monitoring/internal/agent/domain"
)

const (
	accountInterval = 10 * time.Second
	accountMaxAge   = 30 * time.Second
)

type Monitor struct {
	accounts func(context.Context) (domain.Online, error)
	tcp      func(context.Context) (int, error)
	interval time.Duration
	timeout  time.Duration
	started  atomic.Bool
	ready    chan struct{}
	calls    sync.WaitGroup

	mu          sync.RWMutex
	online      domain.Online
	valid       bool
	waitForUser bool
	tcpCount    int
	tcpAt       time.Time
}

// New accepts nil for either disabled source. Each source must honor its context.
func New(accounts func(context.Context) (domain.Online, error), tcp func(context.Context) (int, error), interval, timeout time.Duration, waitForUser bool) (*Monitor, error) {
	if interval <= 0 || timeout <= 0 {
		return nil, errors.New("xray interval and timeout must be positive")
	}
	return &Monitor{
		accounts: accounts, tcp: tcp, interval: interval, timeout: timeout,
		ready: make(chan struct{}), waitForUser: waitForUser,
	}, nil
}

// Ready closes after the first attempt, including a failure or timeout, for
// each enabled source. Disabled sources require no attempt.
func (m *Monitor) Ready() <-chan struct{} { return m.ready }

// Once attempts both sources concurrently. Individual failures only clear
// the corresponding reading. A monitor can be started once, via Once or Run.
func (m *Monitor) Once(ctx context.Context) error { return m.start(ctx, true) }

// Run polls immediately and then on independent schedules until cancellation.
func (m *Monitor) Run(ctx context.Context) error { return m.start(ctx, false) }

// Wait joins outstanding calls, including any that ignored cancellation.
// Call only after Once or Run returns.
func (m *Monitor) Wait() { m.calls.Wait() }

func (m *Monitor) start(ctx context.Context, once bool) error {
	if !m.started.CompareAndSwap(false, true) {
		return errors.New("xray monitor already started")
	}
	var initial, workers sync.WaitGroup
	if m.accounts != nil {
		initial.Add(1)
		workers.Go(func() {
			poll(ctx, m, once, initial.Done, accountInterval, m.accounts, m.setAccounts)
		})
	}
	if m.tcp != nil {
		initial.Add(1)
		workers.Go(func() {
			poll(ctx, m, once, initial.Done, m.interval, m.tcp, m.setTCP)
		})
	}
	initial.Wait()
	close(m.ready)
	if !once {
		<-ctx.Done()
	}
	workers.Wait()
	if once {
		return ctx.Err()
	}
	return nil
}

func (m *Monitor) setAccounts(o domain.Online, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	// Only a successful, timely nonempty sample can confirm an unverified source.
	m.valid = ok && o.UnlabeledCount >= 0 && (!m.waitForUser || o.Count() > 0)
	if !m.valid {
		m.online = domain.Online{SampledAt: m.online.SampledAt}
		return
	}
	m.waitForUser = false
	o.Aliases = slices.Clone(o.Aliases)
	o.SampledAt = time.Now()
	m.online = o
}

func (m *Monitor) setTCP(n int, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !ok || n < 0 {
		m.tcpAt = time.Time{}
		return
	}
	m.tcpCount = n
	m.tcpAt = time.Now()
}

func (m *Monitor) accountsFresh() bool {
	return m.valid && time.Since(m.online.SampledAt) <= accountMaxAge
}

// Snapshot exposes counts only, preserving the last successful account time
// even after a failure or expiration. Use monotonic time for freshness checks.
func (m *Monitor) Snapshot() domain.Xray {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var result domain.Xray
	if !m.online.SampledAt.IsZero() {
		at := m.online.SampledAt.UTC()
		result.AccountsSampledAt = &at
	}
	if m.accountsFresh() {
		count := m.online.Count()
		result.OnlineAccounts = &count
	}
	if !m.tcpAt.IsZero() && time.Since(m.tcpAt)/3 <= m.interval {
		count := m.tcpCount
		result.EstablishedTCP = &count
	}
	return result
}

// Online returns an independent copy of the current list, or no entries when
// the account statistics are unavailable.
func (m *Monitor) Online() (domain.Online, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if !m.accountsFresh() {
		return domain.Online{}, false
	}
	o := m.online
	o.Aliases = slices.Clone(o.Aliases)
	o.SampledAt = o.SampledAt.UTC()
	return o, true
}
