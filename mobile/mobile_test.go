package mobile_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Aralary/vps-monitoring/mobile"
)

func TestMobileContract(t *testing.T) {
	var frames []map[string]any
	out := mobile.Poll("demo")
	if json.Unmarshal([]byte(out), &frames) != nil || len(frames) != 2 || strings.Contains(out, "aliases") {
		t.Fatal("unexpected demo poll")
	}
	if !strings.Contains(mobile.Online("demo", "alpha"), "aliases") || mobile.Online("demo", "missing") != "null" {
		t.Fatal("invalid private channel")
	}
	if mobile.Poll("bad") != "[]" || mobile.Online("bad", "bad") != "null" {
		t.Fatal("invalid configuration accepted")
	}
}
