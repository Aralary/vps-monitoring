package config_test

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aralary/vps-monitoring/internal/agent/config"
)

func TestPrivateXrayConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "private.json")
	load := func(section string) (config.Config, error) {
		t.Helper()
		if err := os.WriteFile(path, []byte(`{"xray":`+section+"}"), 0600); err != nil {
			t.Fatal(err)
		}
		return config.Load([]string{"-config", path}, io.Discard)
	}
	cfg, err := load(`{"tcp_ports":[1],"aliases":{"private":"Клён"}}`)
	if err != nil || cfg.Xray == nil || len(cfg.Xray.TCPPorts) != 1 || cfg.Xray.PollAccounts() || cfg.Xray.Aliases["private"] != "Клён" {
		t.Fatal("private config not loaded")
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	wait := fmt.Sprintf(`{"stats_wait_for_user":true,"binary":%q`, binary)
	cfg, err = load(wait + `,"stats_server":"[::1]:65535"}`)
	if err != nil || cfg.Xray == nil || !cfg.Xray.PollAccounts() || !cfg.Xray.WaitForUser || cfg.Xray.Confirmed || len(cfg.Xray.TCPPorts) != 0 {
		t.Fatal("waiting for an account should enable only statistics polling")
	}
	for _, bad := range []string{
		"null", `{"private":true}`, `{"stats_confirmed":true}`, `{"tcp_ports":[1,1]}`, `{"tcp_ports":[0]}`,
		`{"binary":"private"}`, `{"stats_server":"private"}`, `{"aliases":{"private":"private"}}`,
		`{"stats_wait_for_user":true,"stats_server":"[::1]:65535"}`, wait + `}`, wait + `,"stats_server":"[::]:65535"}`,
		wait + `,"stats_server":"[::1]:65535","stats_confirmed":true}`,
	} {
		if _, err := load(bad); err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal("invalid configuration or insecure diagnostic")
		}
	}
}
