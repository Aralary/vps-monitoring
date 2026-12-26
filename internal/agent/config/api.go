package config

import (
	"encoding/hex"
	"errors"
	"net/netip"
	"strings"

	"github.com/Aralary/vps-monitoring/internal/protocol"
)

type API struct {
	Listen      string       `json:"listen"`
	Certificate string       `json:"certificate"`
	Key         string       `json:"key"`
	Tokens      []Permission `json:"tokens"`
}

type Permission struct {
	SHA256 string `json:"sha256"`
	Online bool   `json:"online"`
}

func (a *API) validate(cfg Config) error {
	if a == nil {
		return nil
	}
	if cfg.Once || cfg.Count > 0 {
		return errors.New("режим HTTPS несовместим с once и count")
	}
	if cfg.Interval >= protocol.MaxAge || cfg.Timeout > protocol.MaxAge-cfg.Interval {
		return errors.New("для HTTPS сумма интервала и таймаута не должна превышать шесть секунд")
	}
	address, err := netip.ParseAddrPort(a.Listen)
	if err != nil || address.Port() == 0 || a.Certificate == "" || a.Key == "" || a.Key == a.Certificate {
		return errors.New("проверьте адрес HTTPS, сертификат и ключ")
	}
	if len(a.Tokens) == 0 || len(a.Tokens) > 128 {
		return errors.New("для HTTPS нужно от 1 до 128 токенов")
	}
	seen := map[string]bool{}
	for _, p := range a.Tokens {
		key := strings.ToLower(p.SHA256)
		if b, err := hex.DecodeString(key); err != nil || len(b) != 32 || seen[key] {
			return errors.New("неверный или повторяющийся отпечаток токена")
		}
		seen[key] = true
	}
	return nil
}
