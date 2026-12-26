package xray

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"strconv"

	"github.com/Aralary/vps-monitoring/internal/agent/domain"
)

var errTCP = errors.New("TCP socket statistics unavailable")

// NewTCP monitors only explicitly selected local ports in this network
// namespace. With no ports configured, TCP collection is disabled.
func NewTCP(ports []uint16) (func(context.Context) (int, error), error) {
	if len(ports) == 0 {
		return nil, nil
	}
	if !domain.ValidTCPPorts(ports) {
		return nil, errors.New("invalid or duplicate TCP port")
	}
	selected := make(map[uint16]bool, len(ports))
	for _, port := range ports {
		selected[port] = true
	}
	return func(ctx context.Context) (int, error) {
		return countTCP(ctx, os.DirFS("/proc/net"), selected)
	}, nil
}

func countTCP(ctx context.Context, root fs.FS, ports map[uint16]bool) (int, error) {
	v4, err := countTable(ctx, root, "tcp", 8, ports)
	if err != nil {
		return 0, err
	}
	v6, err := countTable(ctx, root, "tcp6", 32, ports)
	if err != nil {
		return 0, err
	}
	return v4 + v6, nil
}

func countTable(ctx context.Context, root fs.FS, name string, width int, ports map[uint16]bool) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	file, err := root.Open(name)
	if err != nil {
		return 0, errTCP
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	if !scanner.Scan() {
		return 0, errTCP
	}
	header := bytes.Fields(scanner.Bytes())
	if len(header) < 4 || string(header[0]) != "sl" || string(header[1]) != "local_address" ||
		(string(header[2]) != "rem_address" && string(header[2]) != "remote_address") || string(header[3]) != "st" {
		return 0, errTCP
	}

	count := 0
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		fields := bytes.Fields(scanner.Bytes())
		if len(fields) < 4 || !validEndpoint(fields[1], width) || !validEndpoint(fields[2], width) || len(fields[3]) != 2 {
			return 0, errTCP
		}
		state, err := strconv.ParseUint(string(fields[3]), 16, 8)
		if err != nil {
			return 0, errTCP
		}
		if state != 1 { // TCP_ESTABLISHED
			continue
		}
		port, err := strconv.ParseUint(string(fields[1][width+1:]), 16, 16)
		if err != nil {
			return 0, errTCP
		}
		if ports[uint16(port)] {
			count++
		}
	}
	if scanner.Err() != nil {
		return 0, errTCP
	}
	return count, ctx.Err()
}

// Validate the fixed-width hex fields in the scanner buffer without retaining
// either address or converting it into an IP value.
func validEndpoint(field []byte, width int) bool {
	if len(field) != width+5 || field[width] != ':' {
		return false
	}
	for i, b := range field {
		if i != width && !(b >= '0' && b <= '9' || b >= 'A' && b <= 'F' || b >= 'a' && b <= 'f') {
			return false
		}
	}
	return true
}
