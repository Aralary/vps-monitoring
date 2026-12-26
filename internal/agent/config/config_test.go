package config_test

import (
	"bytes"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Aralary/vps-monitoring/internal/agent/config"
)

func TestConfigFileAndOverrides(t *testing.T) {
	for _, tt := range []struct {
		name string
		file string
		args []string
		want config.Config
	}{
		{
			"partial file", `{"once":true}`, nil,
			config.Config{Once: true, Interval: 2 * time.Second, Timeout: time.Second, ShutdownTimeout: 5 * time.Second},
		},
		{
			"file durations", `{"count":3,"interval":"4s","timeout":"250ms","shutdown_timeout":"9s"}`, nil,
			config.Config{Count: 3, Interval: 4 * time.Second, Timeout: 250 * time.Millisecond, ShutdownTimeout: 9 * time.Second},
		},
		{
			"explicit false", `{"once":true,"timeout":"3s"}`, []string{"-once=false", "-count=2"},
			config.Config{Count: 2, Interval: 2 * time.Second, Timeout: 3 * time.Second, ShutdownTimeout: 5 * time.Second},
		},
		{
			"explicit zero", `{"count":3,"interval":"5s","shutdown_timeout":"8s"}`, []string{"-count=0", "-once", "-interval=1s"},
			config.Config{Once: true, Interval: time.Second, Timeout: time.Second, ShutdownTimeout: 8 * time.Second},
		},
		{
			"file interface", `{"network_interface":"demo0"}`, nil,
			config.Config{NetworkInterface: "demo0", Interval: 2 * time.Second, Timeout: time.Second, ShutdownTimeout: 5 * time.Second},
		},
		{
			"override interface", `{"network_interface":"demo0"}`, []string{"-network-interface", "demo1"},
			config.Config{NetworkInterface: "demo1", Interval: 2 * time.Second, Timeout: time.Second, ShutdownTimeout: 5 * time.Second},
		},
		{
			"restore automatic selection", `{"network_interface":"demo0"}`, []string{"-network-interface="},
			config.Config{Interval: 2 * time.Second, Timeout: time.Second, ShutdownTimeout: 5 * time.Second},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "agent.json")
			if err := os.WriteFile(path, []byte(tt.file), 0600); err != nil {
				t.Fatal(err)
			}
			args := append(tt.args, "-config", path)
			got, err := config.Load(args, io.Discard)
			if err != nil || got != tt.want {
				t.Fatalf("got %+v, %v, want %+v", got, err, tt.want)
			}
		})
	}
}

func TestInvalidConfigFile(t *testing.T) {
	for name, file := range map[string]string{
		"missing":           "",
		"syntax":            `{"private":`,
		"unknown field":     `{"private":true}`,
		"invalid duration":  `{"timeout":"private"}`,
		"wrong type":        `{"interval":123}`,
		"negative count":    `{"count":-1}`,
		"negative timeout":  `{"shutdown_timeout":"-1s"}`,
		"interface number":  `{"network_interface":1}`,
		"interface null":    `{"network_interface":null}`,
		"interface path":    `{"network_interface":"../private"}`,
		"conflicting modes": `{"once":true,"count":1}`,
		"second document":   `{} {"private":true}`,
		"null root":         `null`,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "private-agent.json")
			if file != "" {
				if err := os.WriteFile(path, []byte(file), 0600); err != nil {
					t.Fatal(err)
				}
			}
			var out bytes.Buffer
			_, err := config.Load([]string{"-config", path}, &out)
			if err == nil || out.Len() != 0 || strings.Contains(err.Error(), "private") {
				t.Fatal("expected a sanitized config error and no output")
			}
		})
	}
}

func TestHelp(t *testing.T) {
	var out bytes.Buffer
	_, err := config.Load([]string{"-config", "private", "-network-interface=private", "-help"}, &out)
	if !errors.Is(err, flag.ErrHelp) || strings.Contains(out.String(), "private") {
		t.Fatal("expected help without loading or printing the config path")
	}
	for _, option := range []string{"-config", "-once", "-count", "-interval", "-timeout", "-shutdown-timeout", "-network-interface"} {
		if !strings.Contains(out.String(), option) {
			t.Errorf("missing %s in help", option)
		}
	}
}

func TestInvalidArguments(t *testing.T) {
	for _, arg := range []string{
		"-interval=0", "-timeout=-1s", "-timeout=private", "-private", "private",
		"-config=", "-count=1", "-count=-1", "-shutdown-timeout=0", "-shutdown-timeout=private",
		"-network-interface=private/path", "-network-interface=..", "-network-interface=private name",
	} {
		var out bytes.Buffer
		_, err := config.Load([]string{"-once", arg}, &out)
		if err == nil || out.Len() != 0 || strings.Contains(err.Error(), "private") {
			t.Errorf("argument %q: stdout %q, error %v", arg, out.String(), err)
		}
	}
}
