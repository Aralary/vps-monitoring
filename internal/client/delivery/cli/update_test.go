package cli

import (
	"io"
	"strings"
	"testing"
)

func TestIsolatedUpdateCommands(t *testing.T) {
	for _, s := range []string{"-check-update", "-download-update 1.0.2"} {
		options, err := Parse(strings.Fields(s), io.Discard)
		if err != nil || !(options.CheckUpdate || options.DownloadUpdate == "1.0.2") {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"-demo -check-update", "-check-update -config -", "-check-update -download-update 1.0.2", "-check-update -interval 1s", "-download-update= -demo", "-check-update=false -demo"} {
		if _, err := Parse(strings.Fields(s), io.Discard); err == nil {
			t.Fatal(s)
		}
	}
}
