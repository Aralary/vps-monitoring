package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/Aralary/vps-monitoring/internal/app/vps-agent"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := vpsagent.Run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
