// Package disk measures space used on the root filesystem.
package disk

import "errors"

func usedPercent(blocks, free, available uint64) (float64, error) {
	if free > blocks || available > free {
		return 0, errors.New("inconsistent filesystem block counts")
	}
	// Exclude free blocks reserved for privileged users from usable capacity.
	used := blocks - free
	capacity := used + available
	if capacity == 0 {
		return 0, errors.New("no usable filesystem blocks")
	}
	return float64(used) / float64(capacity) * 100, nil
}
