package config_test

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aralary/vps-monitoring/internal/agent/config"
)

func TestExplicitHTTPS(t *testing.T) {
	f := filepath.Join(t.TempDir(), "private.json")
	load := func(settings any, args ...string) (config.Config, error) {
		t.Helper()
		data, err := json.Marshal(map[string]any{"api": settings})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, data, 0600); err != nil {
			t.Fatal(err)
		}
		return config.Load(append([]string{"-config", f}, args...), io.Discard)
	}
	key := strings.Repeat("a", 64)
	a := config.API{Listen: "[::1]:1", Certificate: "private-cert", Key: "private-key", Tokens: []config.Permission{{SHA256: key}}}
	cfg, err := load(a, "-listen", "[::1]:2")
	if err != nil || cfg.API == nil || cfg.API.Listen != "[::1]:2" || cfg.API.Tokens[0].Online {
		t.Fatal("missing explicit HTTPS or incorrect permissions")
	}
	for _, args := range [][]string{{"-once"}, {"-count=2"}, {"-interval=6s"}, {"-listen=private"}} {
		if _, err := load(a, args...); err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal("unsafe or invalid HTTPS config")
		}
	}
	for _, p := range [][]config.Permission{nil, {{SHA256: "private"}}, {{SHA256: key}, {SHA256: strings.ToUpper(key)}}} {
		a.Tokens = p
		if _, err := load(a); err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal("accepted invalid token settings")
		}
	}
	if _, err := load(map[string]int{"private": 1}); err == nil {
		t.Fatal("unknown fields accepted")
	}
	if _, err := config.Load([]string{"-listen", "[::1]:1"}, io.Discard); err == nil {
		t.Fatal("flag enabled an unconfigured endpoint")
	}
}
