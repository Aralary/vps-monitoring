// Package mobile exposes only JSON strings across the gomobile boundary.
package mobile

import (
	"context"
	"encoding/json"
	"github.com/Aralary/vps-monitoring/internal/client/app"
	"strings"
)

// Poll gets one concurrent round. The caller must run it off the UI thread.
func Poll(config string) string {
	client, err := app.Open(strings.NewReader(config), config == "demo")
	if err != nil {
		return "[]"
	}
	defer client.Close()
	data, err := json.Marshal(client.Once(context.Background()))
	if err != nil {
		return "[]"
	}
	return string(data)
}

// Online is an explicit, one-shot operation. It retains no account list.
func Online(config, id string) string {
	client, err := app.Open(strings.NewReader(config), config == "demo")
	if err != nil {
		return "null"
	}
	defer client.Close()
	result, err := client.Lookup(context.Background(), id)
	if err != nil {
		return "null"
	}
	data, err := json.Marshal(result)
	if err != nil {
		return "null"
	}
	return string(data)
}
