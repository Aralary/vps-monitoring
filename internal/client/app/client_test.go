package app_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/Aralary/vps-monitoring/internal/client/app"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrivateCreation(t *testing.T) {
	var out bytes.Buffer
	path := filepath.Join(t.TempDir(), "private.json")
	args := []string{"-new-token", path}
	if app.Run(t.Context(), args, &out) != nil || out.Len() != 0 {
		t.Fatal("failed private generation")
	}
	data, err := os.ReadFile(path)
	var keys map[string]string
	if err != nil || json.Unmarshal(data, &keys) != nil || len(keys["token"]) != 43 {
		t.Fatal("missing token")
	}
	sum := sha256.Sum256([]byte(keys["token"]))
	if keys["sha256"] != hex.EncodeToString(sum[:]) {
		t.Fatal("invalid fingerprint")
	}
	if app.Run(t.Context(), args, &out) == nil || out.Len() != 0 {
		t.Fatal("overwriting a file was allowed")
	}
}
func TestDemoListIsolation(t *testing.T) {
	var out bytes.Buffer
	run := func(args ...string) error { out.Reset(); return app.Run(t.Context(), args, &out) }
	if run("-demo", "-once") != nil || bytes.Count(out.Bytes(), []byte("\n")) != 2 || strings.Contains(out.String(), "aliases") {
		t.Fatal("unexpected demo stream")
	}
	if run("-demo", "-online", "alpha") != nil || !strings.Contains(out.String(), "aliases") {
		t.Fatal("list not returned")
	}
	if run("-demo", "-online", "unknown") == nil || out.Len() > 0 {
		t.Fatal("unknown id accepted")
	}
	if err := run("-config", "private", "-wrong"); err == nil || strings.Contains(err.Error(), "private") || out.Len() != 0 {
		t.Fatal("unsafe diagnostics")
	}
}
