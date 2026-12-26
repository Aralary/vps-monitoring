package network

import (
	"bufio"
	"context"
	"io/fs"
	"strconv"
	"strings"

	"github.com/Aralary/vps-monitoring/internal/agent/domain"
)

const (
	ipv4Routes  = "proc/net/route"
	ipv6Routes  = "proc/net/ipv6_route"
	routeUp     = 0x0001
	routeReject = 0x0200
)

// Prefer IPv4 on dual-stack hosts. Route metrics only rank routes within a family.
func defaultInterface(ctx context.Context, root fs.FS) string {
	if name := bestRoute(ctx, root, ipv4Routes); name != "" || ctx.Err() != nil {
		return name
	}
	return bestRoute(ctx, root, ipv6Routes)
}

func bestRoute(ctx context.Context, root fs.FS, path string) string {
	file, err := root.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()

	var best string
	var priority uint64
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		if ctx.Err() != nil {
			return ""
		}
		fields := strings.Fields(scanner.Text())
		var name, flags, metric string
		base := 10
		if path == ipv4Routes {
			// A default route has both zero destination and zero netmask.
			if len(fields) < 8 || fields[1] != "00000000" || fields[7] != "00000000" {
				continue
			}
			name, flags, metric = fields[0], fields[3], fields[6]
			// Linux prints "*" for a route without an output device.
			if name == "*" {
				continue
			}
		} else {
			// Ignore destinations and source-specific routes with a prefix.
			const zero = "00000000000000000000000000000000"
			if len(fields) < 10 || fields[0] != zero || fields[1] != "00" || fields[2] != zero || fields[3] != "00" {
				continue
			}
			name, flags, metric = fields[9], fields[8], fields[5]
			base = 16
		}
		bits, err := strconv.ParseUint(flags, 16, 32)
		if err != nil || bits&routeUp == 0 || bits&routeReject != 0 || !domain.ValidInterface(name) {
			continue
		}
		cost, err := strconv.ParseUint(metric, base, 32)
		if err == nil && (best == "" || cost < priority) {
			best, priority = name, cost
		}
	}
	if scanner.Err() != nil {
		return ""
	}
	return best
}
