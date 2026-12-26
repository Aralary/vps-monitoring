package config

import (
	"bytes"
	"encoding/json"
	"errors"

	"github.com/Aralary/vps-monitoring/internal/agent/domain"
)

// Xray is read exclusively from the private agent file.
type Xray struct {
	TCPPorts    []uint16          `json:"tcp_ports"`
	Binary      string            `json:"binary"`
	StatsServer string            `json:"stats_server"`
	Confirmed   bool              `json:"stats_confirmed"`
	Aliases     map[string]string `json:"aliases"`
}

func decodeSection[T any](raw json.RawMessage, dst **T) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(dst) != nil || *dst == nil {
		return errors.New("invalid config section")
	}
	return nil
}

func (x *Xray) valid() bool {
	return x == nil || (domain.ValidXrayAccounts(x.Binary, x.StatsServer, x.Confirmed, x.Aliases) && domain.ValidTCPPorts(x.TCPPorts))
}
