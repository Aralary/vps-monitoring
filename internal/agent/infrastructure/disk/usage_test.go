package disk

import (
	"math"
	"testing"
)

func TestUsedPercent(t *testing.T) {
	for _, tt := range []struct {
		name                    string
		blocks, free, available uint64
		want                    float64
	}{
		{"empty", 100, 100, 95, 0},
		{"reserved blocks", 100, 40, 20, 75},
		{"full for ordinary user", 100, 5, 0, 100},
		{"fractional", 3, 2, 2, 100.0 / 3},
		{"large counters", math.MaxUint64, 0, 0, 100},
	} {
		got, err := usedPercent(tt.blocks, tt.free, tt.available)
		if err != nil || math.Abs(got-tt.want) > 1e-10 {
			t.Errorf("%s: got %g, %v, want %g", tt.name, got, err, tt.want)
		}
	}
}

func TestInvalidBlockCounts(t *testing.T) {
	for _, counts := range [][3]uint64{{0, 0, 0}, {10, 10, 0}, {10, 11, 5}, {10, 3, 4}} {
		if _, err := usedPercent(counts[0], counts[1], counts[2]); err == nil {
			t.Errorf("accepted invalid counters %v", counts)
		}
	}
}
