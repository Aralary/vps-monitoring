package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Aralary/vps-monitoring/internal/collector"
	"github.com/Aralary/vps-monitoring/internal/uptime"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("vps-agent", flag.ContinueOnError)
	// The default flag diagnostics may echo private arguments.
	flags.SetOutput(io.Discard)
	once := flags.Bool("once", false, "вывести один снимок и завершить работу")
	interval := flags.Duration("interval", 2*time.Second, "интервал между замерами")
	timeout := flags.Duration("timeout", time.Second, "максимальная длительность одного замера")
	err := flags.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stdout, "vps-agent [-once] [-interval 2s] [-timeout 1s]")
		fmt.Fprintln(stdout, "Выводит время работы процесса сборщика в JSON. Один снимок на строку.")
		flags.SetOutput(stdout)
		flags.PrintDefaults()
		return 0
	}
	if err != nil || flags.NArg() != 0 || *interval <= 0 || *timeout <= 0 {
		fmt.Fprintln(stderr, "Неверные параметры. Запустите vps-agent -help для справки.")
		return 2
	}

	c, err := collector.New(collector.Module{
		Source:   uptime.New(),
		Interval: *interval,
		Timeout:  *timeout,
	})
	if err != nil {
		fmt.Fprintln(stderr, "Не удалось настроить сборщик.")
		return 1
	}

	encoder := json.NewEncoder(stdout)
	if *once {
		var snapshot collector.Snapshot
		snapshot, err = c.Once(ctx)
		if errors.Is(err, context.Canceled) {
			return 0
		}
		if err == nil {
			err = encoder.Encode(snapshot)
		}
	} else {
		err = c.Run(ctx, func(s collector.Snapshot) error { return encoder.Encode(s) })
	}
	if err != nil {
		fmt.Fprintln(stderr, "Не удалось вывести снимок метрик.")
		return 1
	}
	return 0
}
