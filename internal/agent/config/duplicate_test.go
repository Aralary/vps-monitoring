package config_test

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aralary/vps-monitoring/internal/agent/config"
)

func TestAgentRejectsDuplicateFieldsBeforeMergingPermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent.json")
	load := func(raw string) (config.Config, error) {
		t.Helper()
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		return config.Load([]string{"-config", path}, io.Discard)
	}
	first := strings.Repeat("a", 64)
	second := strings.Repeat("b", 64)
	for _, raw := range []string{
		`{"api":{"listen":"[::1]:1","certificate":"cert","key":"key",
			"tokens":[{"sha256":"` + first + `","online":true}],
			"tokens":[{"sha256":"` + second + `"}]}}`,
		`{"api":{"listen":"[::1]:1","certificate":"cert","key":"key",
			"tokens":[{"sha256":"` + first + `","online":false,"ONLINE":true}]}}`,
		`{"xray":{},"xray":{}}`,
		`{"xray":{"aliases":{"private":"One","\u0070rivate":"Two"}}}`,
	} {
		if _, err := load(raw); err == nil || strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), first) {
			t.Fatal("duplicate setting accepted or disclosed")
		}
	}

	cfg, err := load(`{"xray":{"aliases":{"user":"One","User":"Two"}}}`)
	if err != nil || cfg.Xray == nil || len(cfg.Xray.Aliases) != 2 {
		t.Fatal("case-sensitive Xray account IDs must remain distinct")
	}
}
