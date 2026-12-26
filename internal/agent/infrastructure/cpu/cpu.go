// Package cpu measures aggregate Linux CPU usage between consecutive samples.
package cpu

import (
	"bufio"
	"context"
	"errors"
	"io/fs"
	"os"
	"strconv"
	"strings"
)

// The first eight counters include guest time in user and nice already.
type counters [8]uint64

// Source keeps the previous reading. Calls to Read must be sequential.
type Source struct {
	proc     fs.FS
	previous *counters
}

func New() *Source {
	return &Source{proc: os.DirFS("/proc")}
}

// Read returns the percentage of ticks spent outside idle and iowait.
// The first reading after a gap establishes a new baseline.
func (s *Source) Read(ctx context.Context) (float64, error) {
	previous := s.previous
	s.previous = nil
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	current, err := readCounters(s.proc)
	if err != nil {
		return 0, err
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	s.previous = &current
	if previous == nil {
		return 0, errors.New("need a second CPU sample")
	}

	var busy, idle float64
	for i, ticks := range current {
		if ticks < previous[i] {
			return 0, errors.New("CPU counter decreased")
		}
		// Subtract before conversion so large cumulative counters keep small deltas.
		delta := float64(ticks - previous[i])
		switch i {
		case 3, 4: // idle, iowait
			idle += delta
		default: // user, nice, system, irq, softirq, steal
			busy += delta
		}
	}
	if busy+idle == 0 {
		return 0, errors.New("CPU counters did not advance")
	}
	return busy / (busy + idle) * 100, nil
}

func readCounters(proc fs.FS) (counters, error) {
	if proc == nil {
		return counters{}, fs.ErrInvalid
	}
	file, err := proc.Open("stat")
	if err != nil {
		return counters{}, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	if !scanner.Scan() {
		return counters{}, errors.New("missing CPU statistics")
	}
	fields := strings.Fields(scanner.Text())
	var sample counters
	if len(fields) < len(sample)+1 || fields[0] != "cpu" {
		return counters{}, errors.New("invalid aggregate CPU statistics")
	}
	for i := range sample {
		ticks, err := strconv.ParseUint(fields[i+1], 10, 64)
		if err != nil {
			return counters{}, errors.New("invalid CPU counter")
		}
		sample[i] = ticks
	}
	return sample, nil
}
