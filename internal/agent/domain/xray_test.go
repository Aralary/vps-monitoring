package domain_test

import (
	"net"
	"strings"
	"testing"

	"github.com/Aralary/vps-monitoring/internal/agent/domain"
)

func TestValidStatsServer(t *testing.T) {
	for _, s := range []string{net.JoinHostPort(net.IPv4(127, 0, 0, 1).String(), "65535"), "[::1]:65535"} {
		if !domain.ValidStatsServer(s) {
			t.Error("loopback server rejected")
		}
	}
	for _, s := range []string{
		"", "localhost:65535", "[::1]:0", "[::1]:65536", "[::1%test]:65535",
		net.JoinHostPort(net.IPv4zero.String(), "65535"), "[::]:65535", "[2001:db8::1]:65535", "dns:///[::1]:65535",
	} {
		if domain.ValidStatsServer(s) {
			t.Error("invalid stats server accepted")
		}
	}
}

func TestValidAliases(t *testing.T) {
	if !domain.ValidAliases(nil) || !domain.ValidAliases(map[string]string{"a@example.invalid": "Клён", "b": "Луна 2"}) {
		t.Fatal("valid mapping rejected")
	}
	for _, aliases := range []map[string]string{
		{"": "Alias"}, {"a>>>b": "Alias"}, {"id\x00": "Alias"}, {"a": ""},
		{"a": "x", "b": "x"}, {"a": "b", "b": "x"}, {"a": "a"},
		{"a": " x"}, {"a": "x\ny"}, {"a": "\xff"}, {"a": "a@example.invalid"},
		{"a": "::1"}, {"a": net.IPv4(127, 0, 0, 1).String()}, {"a": "[::1]:65535"}, {"a": strings.Repeat("0", 32)},
	} {
		if domain.ValidAliases(aliases) {
			t.Error("unsafe mapping accepted")
		}
	}
}
