package vpsagent_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Aralary/vps-monitoring/internal/app/vps-agent"
)

func TestConfigFileAndOverrides(t *testing.T) {
	for _, tt := range []struct {
		name string
		file string
		args []string
		want vpsagent.Config
	}{
		{
			"partial file", `{"once":true}`, nil,
			vpsagent.Config{Once: true, Interval: 2 * time.Second, Timeout: time.Second, ShutdownTimeout: 5 * time.Second},
		},
		{
			"file durations", `{"count":3,"interval":"4s","timeout":"250ms","shutdown_timeout":"9s"}`, nil,
			vpsagent.Config{Count: 3, Interval: 4 * time.Second, Timeout: 250 * time.Millisecond, ShutdownTimeout: 9 * time.Second},
		},
		{
			"explicit false", `{"once":true,"timeout":"3s"}`, []string{"-once=false", "-count=2"},
			vpsagent.Config{Count: 2, Interval: 2 * time.Second, Timeout: 3 * time.Second, ShutdownTimeout: 5 * time.Second},
		},
		{
			"explicit zero", `{"count":3,"interval":"5s","shutdown_timeout":"8s"}`, []string{"-count=0", "-once", "-interval=1s"},
			vpsagent.Config{Once: true, Interval: time.Second, Timeout: time.Second, ShutdownTimeout: 8 * time.Second},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "agent.json")
			if err := os.WriteFile(path, []byte(tt.file), 0600); err != nil {
				t.Fatal(err)
			}
			args := append(tt.args, "-config", path)
			got, err := vpsagent.ParseFlags(args, io.Discard)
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
			_, err := vpsagent.ParseFlags([]string{"-config", path}, &out)
			if err == nil || out.Len() != 0 || strings.Contains(err.Error(), "private") {
				t.Fatal("expected a sanitized config error and no output")
			}
		})
	}
}
