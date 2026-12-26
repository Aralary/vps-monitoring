package domain

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

// System is present when the agent collects OS metrics. A nil reading is unknown.
type System struct {
	CPUPercent *float64
	Memory     *Memory
	Network    *Network
}

type Memory struct {
	UsedBytes  uint64
	TotalBytes uint64
}

func (m Memory) UsedPercent() float64 {
	return 100 * float64(m.UsedBytes) / float64(m.TotalBytes)
}

type Network struct {
	Interface     string
	State         string
	RXBytesPerSec *float64
	TXBytesPerSec *float64
}

// ValidInterface accepts a single Linux interface name, never a path.
func ValidInterface(name string) bool {
	if name == "" || len(name) > 15 || name == "." || name == ".." || !utf8.ValidString(name) {
		return false
	}
	return !strings.ContainsAny(name, "/\\:") && strings.IndexFunc(name, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}) < 0
}

// ValidRate disallows negative or non-JSON numbers but preserves a measured zero.
func ValidRate(value *float64) bool {
	return value != nil && *value >= 0 && !math.IsInf(*value, 0)
}

func cloneValue[T any](src *T) *T {
	if src == nil {
		return nil
	}
	value := *src
	return &value
}

func (n Network) Clone() *Network {
	n.RXBytesPerSec = cloneValue(n.RXBytesPerSec)
	n.TXBytesPerSec = cloneValue(n.TXBytesPerSec)
	return &n
}

func (s System) Clone() *System {
	s.CPUPercent = cloneValue(s.CPUPercent)
	s.Memory = cloneValue(s.Memory)
	if s.Network != nil {
		s.Network = s.Network.Clone()
	}
	return &s
}
