package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/Aralary/vps-monitoring/internal/app/vps-agent"
)

func main() {
	cfg, err := vpsagent.ParseFlags(os.Args[1:], os.Stdout)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "vps-agent:", err)
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// Restore the default signal action during shutdown so a second signal can force exit.
	restore := context.AfterFunc(ctx, stop)
	err = vpsagent.Run(ctx, cfg, os.Stdout)
	restore()
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "vps-agent:", err)
		os.Exit(1)
	}
}
