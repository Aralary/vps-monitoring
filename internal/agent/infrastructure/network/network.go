// Package network reads Linux interface state and traffic counters from sysfs.
package network

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Aralary/vps-monitoring/internal/agent/domain"
)

type sample struct {
	name   string
	index  uint64
	rx, tx *counter
}

type counter struct {
	bytes uint64
	at    time.Time
}

// Source tracks consecutive samples for one interface. Read calls must be serial.
type Source struct {
	iface string
	root  fs.FS
	now   func() time.Time
	last  sample
}

// New follows the default route when iface is empty.
func New(iface string) *Source {
	return &Source{iface: iface, root: os.DirFS("/"), now: time.Now}
}

var errUnavailable = errors.New("network interface unavailable")

func (s *Source) Read(ctx context.Context) (*domain.Network, error) {
	// Any failed or canceled read breaks the sequence.
	prev := s.last
	s.last = sample{}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	name := s.iface
	if name == "" {
		name = defaultInterface(ctx, s.root)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !domain.ValidInterface(name) {
		return nil, errUnavailable
	}

	dir := "sys/class/net/" + name + "/"
	index := s.index(dir)
	state := s.read(dir + "operstate")
	switch state {
	case "unknown", "notpresent", "down", "lowerlayerdown", "testing", "dormant", "up":
	default:
		state = ""
	}
	next := sample{
		name:  name,
		index: index,
		rx:    s.counter(dir + "statistics/rx_bytes"),
		tx:    s.counter(dir + "statistics/tx_bytes"),
	}
	// A replacement between sysfs reads makes both counters ambiguous.
	if index == 0 || s.index(dir) != index {
		next = sample{}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if state == "" && next.rx == nil && next.tx == nil {
		return nil, errUnavailable
	}
	s.last = next
	result := &domain.Network{Interface: name, State: state}
	// The same interface name may have been reused after a device was removed.
	if next.index != 0 && prev.name == name && prev.index == next.index {
		result.RXBytesPerSec = rate(prev.rx, next.rx)
		result.TXBytesPerSec = rate(prev.tx, next.tx)
	}
	return result, nil
}

func (s *Source) read(path string) string {
	data, err := fs.ReadFile(s.root, path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func (s *Source) index(dir string) uint64 {
	v, err := strconv.ParseUint(s.read(dir+"ifindex"), 10, 31)
	if err != nil {
		return 0
	}
	return v
}

func (s *Source) counter(path string) *counter {
	value, err := strconv.ParseUint(s.read(path), 10, 64)
	if err != nil {
		return nil
	}
	return &counter{bytes: value, at: s.now()}
}

func rate(before, after *counter) *float64 {
	if before == nil || after == nil || after.bytes < before.bytes || !after.at.After(before.at) {
		return nil
	}
	v := float64(after.bytes-before.bytes) / after.at.Sub(before.at).Seconds()
	return &v
}
