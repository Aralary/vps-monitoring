// Package app wires the CLI and mobile bindings to the same polling logic.
package app

import (
	"context"
	"io"

	"github.com/Aralary/vps-monitoring/internal/client/config"
	"github.com/Aralary/vps-monitoring/internal/client/domain"
	"github.com/Aralary/vps-monitoring/internal/client/infrastructure/demo"
	"github.com/Aralary/vps-monitoring/internal/client/infrastructure/https"
	"github.com/Aralary/vps-monitoring/internal/client/usecase"
)

type Client struct {
	*usecase.Monitor
	close func()
}

func (c *Client) Close() { c.close() }

func Open(settings io.Reader, synthetic bool) (*Client, error) {
	if synthetic {
		return &Client{Monitor: usecase.New(demo.Servers(), demo.Reader{}), close: func() {}}, nil
	}
	servers, err := config.Parse(settings)
	if err != nil {
		return nil, err
	}
	reader := https.New(servers...)
	return &Client{Monitor: usecase.New(servers, reader), close: reader.Close}, nil
}

func (c *Client) Lookup(ctx context.Context, id string) (domain.Result, error) {
	if domain.ValidID(id) {
		if result, ok := c.Online(ctx, id); ok {
			return result, nil
		}
	}
	return domain.Result{}, config.ErrConfig
}
