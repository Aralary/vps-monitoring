package https

import (
	"encoding/json"
	"regexp"
	"time"

	"github.com/Aralary/vps-monitoring/internal/client/domain"
	"github.com/Aralary/vps-monitoring/internal/protocol"
)

var metricID = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$`)

func decode(s domain.Server, online bool, data []byte, now time.Time) domain.Result {
	if online {
		return decodeOnline(s, data, now)
	}
	// Decode extension records independently: an unknown or malformed entry
	// must not suppress healthy metrics. Never pass the raw response to a UI.
	var frame struct {
		*protocol.System
		SampledAt time.Time       `json:"sampled_at"`
		Xray      *xrayFields     `json:"xray"`
		Extra     json.RawMessage `json:"extra_metrics"`
	}
	if json.Unmarshal(data, &frame) != nil || !validTime(frame.SampledAt) || frame.System == nil {
		return s.Result(domain.Invalid)
	}
	if !fresh(frame.SampledAt, now, protocol.MaxAge) {
		return s.Result(domain.Stale)
	}
	if !percent(frame.CPUPercent) {
		frame.CPUPercent = nil
	}
	if mem := frame.Memory; mem != nil {
		if mem.TotalBytes == 0 || mem.UsedBytes > mem.TotalBytes {
			frame.Memory = nil
		} else {
			mem.UsedPercent = 100 * float64(mem.UsedBytes) / float64(mem.TotalBytes)
		}
	}
	if net := frame.Network; net != nil {
		if net.RXBytesPerSec != nil && *net.RXBytesPerSec < 0 {
			net.RXBytesPerSec = nil
		}
		if net.TXBytesPerSec != nil && *net.TXBytesPerSec < 0 {
			net.TXBytesPerSec = nil
		}
		if net.Interface != nil && !domain.Label(*net.Interface, 32) {
			net.Interface = nil
		}
		if net.State != nil && !domain.Label(*net.State, 32) {
			net.State = nil
		}
	}
	result := s.Result(domain.OK)
	result.Metrics = &protocol.Metrics{
		System: frame.System, SampledAt: frame.SampledAt,
		Xray: frame.Xray.decode(now), ExtraMetrics: extras(frame.Extra, frame.SampledAt),
	}
	return result
}

// Account polling has its own clock. Invalid account times leave TCP intact.
type xrayFields struct {
	OnlineAccounts    *int            `json:"online_accounts"`
	AccountsSampledAt json.RawMessage `json:"accounts_sampled_at"`
	EstablishedTCP    *int            `json:"established_tcp"`
}

func (x *xrayFields) decode(now time.Time) *protocol.Xray {
	if x == nil {
		return nil
	}
	result := &protocol.Xray{}
	if x.EstablishedTCP != nil && *x.EstablishedTCP >= 0 {
		result.EstablishedTCP = x.EstablishedTCP
	}
	var at time.Time
	if json.Unmarshal(x.AccountsSampledAt, &at) == nil && validTime(at) {
		result.AccountsSampledAt = &at
		if x.OnlineAccounts != nil && *x.OnlineAccounts >= 0 && fresh(at, now, protocol.OnlineMaxAge) {
			result.OnlineAccounts = x.OnlineAccounts
		}
	}
	return result
}

// time.Time can parse offsets that cannot be re-encoded in the UI stream.
func validTime(at time.Time) bool {
	if at.IsZero() {
		return false
	}
	_, err := at.MarshalJSON()
	return err == nil
}

func fresh(at, now time.Time, age time.Duration) bool {
	return !at.After(now.Add(age)) && now.Sub(at) <= age
}
func percent(v *float64) bool { return v == nil || *v >= 0 && *v <= 100 }

func extras(raw json.RawMessage, sampledAt time.Time) []protocol.ExtraMetric {
	var input []json.RawMessage
	result := []protocol.ExtraMetric{}
	if json.Unmarshal(raw, &input) != nil {
		return result
	}
	seen := make(map[string]bool)
	for _, message := range input {
		var v protocol.ExtraMetric
		if json.Unmarshal(message, &v) != nil || len(v.ID) > 128 || !metricID.MatchString(v.ID) || seen[v.ID] ||
			!domain.Label(v.Label, 128) || v.Unit != "" && !domain.Label(v.Unit, 32) ||
			v.Unit == "%" && !percent(v.Value) || v.Value != nil && v.SampledAt == nil ||
			v.SampledAt != nil && (!validTime(*v.SampledAt) || v.SampledAt.After(sampledAt)) {
			continue
		}
		if v.View != "sparkline" && !(v.View == "bar" && v.Unit == "%") {
			v.View = "number"
		}
		seen[v.ID] = true
		result = append(result, v)
	}
	return result
}

func decodeOnline(s domain.Server, data []byte, now time.Time) domain.Result {
	var v struct {
		At      time.Time `json:"accounts_sampled_at"`
		Count   *int      `json:"online_accounts"`
		Aliases []string  `json:"aliases"`
		Missing *int      `json:"unlabeled_count"`
	}
	if json.Unmarshal(data, &v) != nil || v.Count == nil || v.Missing == nil || v.Aliases == nil ||
		*v.Missing < 0 || *v.Count < *v.Missing || *v.Count-*v.Missing != len(v.Aliases) || !validTime(v.At) {
		return s.Result(domain.Invalid)
	}
	if !fresh(v.At, now, protocol.OnlineMaxAge) {
		return s.Result(domain.Stale)
	}
	seen := make(map[string]bool)
	for _, label := range v.Aliases {
		if !domain.Label(label, 128) || seen[label] {
			return s.Result(domain.Invalid)
		}
		seen[label] = true
	}
	result := s.Result(domain.OK)
	result.Online = &protocol.Online{AccountsSampledAt: v.At, OnlineAccounts: *v.Count, Aliases: v.Aliases, UnlabeledCount: *v.Missing}
	return result
}
