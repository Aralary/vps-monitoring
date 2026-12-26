// Package memory measures Linux RAM usage using the kernel's available-memory estimate.
package memory

import (
	"context"
	"errors"
	"io/fs"
	"math"
	"os"
	"strconv"
	"strings"
)

type Source struct {
	proc fs.FS
}

func New() *Source {
	return &Source{proc: os.DirFS("/proc")}
}

// Read returns used and total physical memory in bytes.
func (s *Source) Read(ctx context.Context) (usedBytes, totalBytes uint64, err error) {
	if err := ctx.Err(); err != nil {
		return 0, 0, err
	}
	if s.proc == nil {
		return 0, 0, fs.ErrInvalid
	}
	data, err := fs.ReadFile(s.proc, "meminfo")
	if err != nil {
		return 0, 0, err
	}
	if err := ctx.Err(); err != nil {
		return 0, 0, err
	}

	values := make(map[string]uint64, 2)
	for line := range strings.Lines(string(data)) {
		fields := strings.Fields(line)
		if len(fields) == 0 || (fields[0] != "MemTotal:" && fields[0] != "MemAvailable:") {
			continue
		}
		if _, seen := values[fields[0]]; seen || len(fields) != 3 || fields[2] != "kB" {
			return 0, 0, errors.New("invalid memory statistics")
		}
		// Linux meminfo labels values in units of 1024 bytes as kB.
		kib, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil || kib > math.MaxUint64/1024 {
			return 0, 0, errors.New("invalid memory size")
		}
		values[fields[0]] = kib * 1024
	}
	totalBytes = values["MemTotal:"]
	available, ok := values["MemAvailable:"]
	if !ok || totalBytes == 0 || available > totalBytes {
		return 0, 0, errors.New("missing or inconsistent memory statistics")
	}
	return totalBytes - available, totalBytes, nil
}
