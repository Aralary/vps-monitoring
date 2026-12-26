package domain_test

import (
	"math"
	"testing"

	"github.com/Aralary/vps-monitoring/internal/agent/domain"
)

func TestValidInterface(t *testing.T) {
	for _, name := range []string{"lo", "demo.1", "demo-a_b", "abcdefghijklmno"} {
		if !domain.ValidInterface(name) {
			t.Errorf("rejected interface %q", name)
		}
	}
	for _, name := range []string{
		"", ".", "..", "demo/1", "demo\\1", "demo:1", "a b", "a\x00b", "a\nb",
		"abcdefghijklmnop", "абвгдежз", "\xff",
	} {
		if domain.ValidInterface(name) {
			t.Errorf("accepted interface %q", name)
		}
	}
}

func TestValidRate(t *testing.T) {
	if domain.ValidRate(nil) {
		t.Fatal("missing rate was treated as a measurement")
	}
	for _, v := range []float64{-1, math.NaN(), math.Inf(1), math.Inf(-1)} {
		if domain.ValidRate(&v) {
			t.Errorf("accepted rate %g", v)
		}
	}
	for _, v := range []float64{0, 0.1, 1000} {
		if !domain.ValidRate(&v) {
			t.Errorf("rejected rate %g", v)
		}
	}
}
