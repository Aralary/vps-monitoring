// Package protocol defines the public wire types shared by the Go agent and its clients.
package protocol

import (
	"regexp"
	"time"
)

const (
	MetricsPath  = "/v1/metrics"
	OnlinePath   = "/v1/xray/online"
	MaxAge       = 6 * time.Second
	OnlineMaxAge = 30 * time.Second
)

var tokenPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{43,128}$`)

func ValidToken(token string) bool { return tokenPattern.MatchString(token) }

type Metrics struct {
	SampledAt time.Time `json:"sampled_at"`
	*System
	Xray         *Xray         `json:"xray,omitempty"`
	ExtraMetrics []ExtraMetric `json:"extra_metrics"`
}

type Xray struct {
	OnlineAccounts    *int       `json:"online_accounts"`
	AccountsSampledAt *time.Time `json:"accounts_sampled_at"`
	EstablishedTCP    *int       `json:"established_tcp"`
}

// Embedding a nil *System omits the entire group on platforms without
// system collection. A configured group always includes all three fields.
type System struct {
	CPUPercent *float64 `json:"cpu_percent"`
	Memory     *Memory  `json:"memory"`
	Network    *Network `json:"network"`
}

type Memory struct {
	UsedBytes   uint64  `json:"used_bytes"`
	TotalBytes  uint64  `json:"total_bytes"`
	UsedPercent float64 `json:"used_percent"`
}

type Network struct {
	Interface     *string  `json:"interface"`
	State         *string  `json:"state"`
	RXBytesPerSec *float64 `json:"rx_bytes_per_sec"`
	TXBytesPerSec *float64 `json:"tx_bytes_per_sec"`
}

type ExtraMetric struct {
	ID        string     `json:"id"`
	Label     string     `json:"label"`
	Unit      string     `json:"unit"`
	View      string     `json:"view"`
	Value     *float64   `json:"value"`
	SampledAt *time.Time `json:"sampled_at"`
}

type Online struct {
	AccountsSampledAt time.Time `json:"accounts_sampled_at"`
	OnlineAccounts    int       `json:"online_accounts"`
	Aliases           []string  `json:"aliases"`
	UnlabeledCount    int       `json:"unlabeled_count"`
}
