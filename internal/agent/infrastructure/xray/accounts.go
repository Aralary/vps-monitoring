// Package xray reads local Xray statistics and Linux TCP socket tables.
package xray

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/Aralary/vps-monitoring/internal/agent/domain"
)

const maxOutput = 1 << 20

var errAccounts = errors.New("Xray account statistics unavailable")

// NewAccounts leaves polling disabled until the operator has verified online
// statistics with an active account. An empty response alone cannot confirm it.
func NewAccounts(binary, server string, confirmed bool, aliases map[string]string) (func(context.Context) (domain.Online, error), error) {
	if !domain.ValidXrayAccounts(binary, server, confirmed, aliases) {
		return nil, errors.New("invalid Xray account settings")
	}
	if !confirmed {
		return nil, nil
	}
	aliases = maps.Clone(aliases)
	return func(ctx context.Context) (domain.Online, error) {
		cmd := exec.CommandContext(ctx, binary, "api", "statsgetallonlineusers", "--server="+server)
		// Inherit neither proxy settings nor agent secrets. Discard stderr,
		// including any diagnostics that echo arguments or account data.
		cmd.Env = []string{}
		cmd.WaitDelay = 100 * time.Millisecond
		var output limitedOutput
		cmd.Stdout = &output
		if err := cmd.Run(); err != nil || ctx.Err() != nil {
			return domain.Online{}, errAccounts
		}
		return parseOnline(output.data.Bytes(), aliases)
	}, nil
}

// Keep the buffer private so io.Copy cannot bypass Write via ReadFrom.
type limitedOutput struct {
	data bytes.Buffer
}

func (w *limitedOutput) Write(p []byte) (int, error) {
	if len(p) > maxOutput-w.data.Len() {
		return 0, errAccounts
	}
	return w.data.Write(p)
}

func parseOnline(data []byte, aliases map[string]string) (domain.Online, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return domain.Online{}, errAccounts
	}
	// Xray's JSON formatter omits a nil repeated field after a gRPC round trip.
	// Both {} and {"users":[]} represent an empty sample. Reject other shapes,
	// repeated keys and trailing output rather than publishing a partial count.
	var keys []string
	if decoder.More() {
		name, err := decoder.Token()
		if err != nil || name != "users" || decoder.Decode(&keys) != nil || keys == nil {
			return domain.Online{}, errAccounts
		}
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim('}') {
		return domain.Online{}, errAccounts
	}
	if _, err := decoder.Token(); err != io.EOF {
		return domain.Online{}, errAccounts
	}

	ids := make(map[string]bool)
	for _, key := range keys {
		rest, prefix := strings.CutPrefix(key, "user>>>")
		id, suffix := strings.CutSuffix(rest, ">>>online")
		if !prefix || !suffix || !domain.ValidAccountID(id) {
			return domain.Online{}, errAccounts
		}
		ids[id] = true
	}
	result := domain.Online{Aliases: []string{}}
	for id := range ids {
		// An alias can coincide with an unconfigured account ID.
		if alias, ok := aliases[id]; ok && !ids[alias] {
			result.Aliases = append(result.Aliases, alias)
		} else {
			result.UnlabeledCount++
		}
	}
	slices.Sort(result.Aliases)
	return result, nil
}
