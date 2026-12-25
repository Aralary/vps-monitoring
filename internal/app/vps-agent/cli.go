package vpsagent

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/Aralary/vps-monitoring/internal/collector"
)

// Run starts the agent with command-line arguments excluding the program name
// and returns the process exit code.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	var cfg config
	flags := flag.NewFlagSet("vps-agent", flag.ContinueOnError)
	// The default flag diagnostics may echo private arguments.
	flags.SetOutput(io.Discard)
	flags.BoolVar(&cfg.once, "once", false, "вывести один снимок и завершить работу")
	flags.DurationVar(&cfg.interval, "interval", 2*time.Second, "интервал между замерами")
	flags.DurationVar(&cfg.timeout, "timeout", time.Second, "максимальная длительность одного замера")
	err := flags.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stdout, "vps-agent [-once] [-interval 2s] [-timeout 1s]")
		fmt.Fprintln(stdout, "Выводит время работы процесса сборщика в JSON. Один снимок на строку.")
		flags.SetOutput(stdout)
		flags.PrintDefaults()
		return 0
	}
	if err != nil || flags.NArg() != 0 || cfg.interval <= 0 || cfg.timeout <= 0 {
		fmt.Fprintln(stderr, "Неверные параметры. Запустите vps-agent -help для справки.")
		return 2
	}

	a, err := newAgent(cfg)
	if err != nil {
		fmt.Fprintln(stderr, "Не удалось настроить сборщик.")
		return 1
	}

	encoder := json.NewEncoder(stdout)
	err = a.run(ctx, func(s collector.Snapshot) error { return encoder.Encode(s) })
	if err != nil {
		fmt.Fprintln(stderr, "Не удалось вывести снимок метрик.")
		return 1
	}
	return 0
}
