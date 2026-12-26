package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Aralary/vps-monitoring/internal/app/vps-agent"
)

func main() {
	// A closed consumer must reach the normal write-error and cleanup path.
	signal.Ignore(syscall.SIGPIPE)

	cfg, err := vpsagent.ParseFlags(os.Args[1:], os.Stdout)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		exitWithError(2, err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// Restore the default signal action during shutdown so a second signal can force exit.
	restore := context.AfterFunc(ctx, stop)
	err = vpsagent.Run(ctx, cfg, os.Stdout)
	restore()
	stop()
	if err != nil {
		exitWithError(1, err)
	}
}

func exitWithError(code int, err error) {
	// stderr may share the blocked stdout pipe. Never start another write
	// after the shutdown deadline, and bound diagnostics on other failures.
	if !errors.Is(err, vpsagent.ErrShutdownTimeout) {
		written := make(chan struct{})
		go func() {
			fmt.Fprintln(os.Stderr, "vps-agent:", err)
			close(written)
		}()
		select {
		case <-written:
		case <-time.After(100 * time.Millisecond):
		}
	}
	os.Exit(code)
}
