package domain

import (
	"net/netip"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Xray contains only aggregate readings suitable for the metrics endpoint.
type Xray struct {
	OnlineAccounts    *int
	AccountsSampledAt *time.Time
	EstablishedTCP    *int
}

// Online is the separately authorized view of the same account sample.
type Online struct {
	Aliases        []string
	UnlabeledCount int
	SampledAt      time.Time
}

func (o Online) Count() int {
	return len(o.Aliases) + o.UnlabeledCount
}

// ValidXrayAccounts allows partial settings until statistics are confirmed.
func ValidXrayAccounts(binary, server string, confirmed bool, aliases map[string]string) bool {
	if confirmed && (binary == "" || server == "") {
		return false
	}
	if binary != "" && (!filepath.IsAbs(binary) || strings.ContainsRune(binary, 0)) {
		return false
	}
	return (server == "" || ValidStatsServer(server)) && ValidAliases(aliases)
}

// ValidTCPPorts accepts an empty list to disable the TCP source.
func ValidTCPPorts(ports []uint16) bool {
	seen := make(map[uint16]bool, len(ports))
	for _, port := range ports {
		if port == 0 || seen[port] {
			return false
		}
		seen[port] = true
	}
	return true
}

// ValidStatsServer requires a literal loopback address and a nonzero port.
func ValidStatsServer(server string) bool {
	addr, err := netip.ParseAddrPort(server)
	return err == nil && addr.Addr().IsLoopback() && addr.Addr().Zone() == "" && addr.Port() != 0
}

// ValidAccountID rejects ambiguous Xray counter keys.
func ValidAccountID(id string) bool {
	return id != "" && strings.TrimSpace(id) == id && !strings.Contains(id, ">>>") &&
		strings.IndexFunc(id, func(r rune) bool { return !unicode.IsPrint(r) || r == utf8.RuneError }) < 0
}

var uuid = regexp.MustCompile(`(?i)^[0-9a-f]{8}-?[0-9a-f]{4}-?[0-9a-f]{4}-?[0-9a-f]{4}-?[0-9a-f]{12}$`)

// ValidAliases prevents accidental reuse of identifiers as display names.
func ValidAliases(aliases map[string]string) bool {
	seen := make(map[string]bool, len(aliases))
	for id, alias := range aliases {
		if !ValidAccountID(id) || !ValidAccountID(alias) || seen[alias] {
			return false
		}
		if _, isID := aliases[alias]; isID || strings.Contains(alias, "@") || uuid.MatchString(alias) {
			return false
		}
		if _, err := netip.ParseAddr(alias); err == nil {
			return false
		}
		if _, err := netip.ParseAddrPort(alias); err == nil {
			return false
		}
		seen[alias] = true
	}
	return true
}
