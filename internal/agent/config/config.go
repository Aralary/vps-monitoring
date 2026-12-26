// Package config loads and validates the agent's startup settings.
package config

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/Aralary/vps-monitoring/internal/agent/domain"
)

// Config contains the validated runtime settings of one agent.
type Config struct {
	Once             bool
	Count            int
	Interval         time.Duration
	Timeout          time.Duration
	ShutdownTimeout  time.Duration
	NetworkInterface string
	Xray             *Xray
	API              *API
}

// Validate checks the combined settings after applying file and flag overrides.
func (cfg Config) Validate() error {
	switch {
	case cfg.Interval <= 0:
		return errors.New("интервал опроса должен быть положительным")
	case cfg.Timeout <= 0:
		return errors.New("таймаут замера должен быть положительным")
	case cfg.ShutdownTimeout <= 0:
		return errors.New("таймаут остановки должен быть положительным")
	case cfg.Count < 0:
		return errors.New("число снимков не может быть отрицательным")
	case cfg.Once && cfg.Count > 0:
		return errors.New("выберите либо -once, либо -count с положительным числом снимков")
	case cfg.NetworkInterface != "" && !domain.ValidInterface(cfg.NetworkInterface):
		return errors.New("неверное имя сетевого интерфейса")
	case !cfg.Xray.valid():
		return errors.New("неверные настройки Xray")
	}
	return cfg.API.validate(cfg)
}

// Load resolves explicit flags over a JSON file over built-in defaults.
// Help is written only on an explicit request and reported as flag.ErrHelp.
func Load(args []string, help io.Writer) (Config, error) {
	var cfg Config
	var path, listen string
	flags := flag.NewFlagSet("vps-agent", flag.ContinueOnError)
	// Default diagnostics can echo private arguments or paths.
	flags.SetOutput(io.Discard)
	flags.StringVar(&path, "config", "", "путь к файлу настроек JSON")
	flags.StringVar(&listen, "listen", "", "переопределить адрес HTTPS из раздела api")
	flags.BoolVar(&cfg.Once, "once", false, "дождаться всех модулей и вывести один снимок")
	flags.IntVar(&cfg.Count, "count", 0, "число снимков при периодическом опросе (0 без ограничения)")
	flags.DurationVar(&cfg.Interval, "interval", 2*time.Second, "интервал между замерами")
	flags.DurationVar(&cfg.Timeout, "timeout", time.Second, "максимальная длительность одного замера")
	flags.DurationVar(&cfg.ShutdownTimeout, "shutdown-timeout", 5*time.Second, "сколько ждать завершения работы")
	flags.StringVar(&cfg.NetworkInterface, "network-interface", "", "имя сетевого интерфейса, пустое значение выбирает интерфейс основного маршрута")

	err := flags.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(help, "vps-agent [параметры]")
		fmt.Fprintln(help, "Выводит JSON или обслуживает HTTPS при наличии api. Флаги имеют приоритет над файлом настроек.")
		flags.SetOutput(help)
		flags.PrintDefaults()
		return Config{}, flag.ErrHelp
	}
	if err != nil || flags.NArg() != 0 {
		return Config{}, errors.New("неверные параметры. Запустите vps-agent -help для справки")
	}
	explicit := make(map[string]bool)
	flags.Visit(func(f *flag.Flag) { explicit[f.Name] = true })
	if explicit["config"] {
		if err := cfg.loadFile(path, explicit); err != nil {
			return Config{}, err
		}
	}
	if explicit["listen"] {
		if cfg.API == nil {
			return Config{}, errors.New("для -listen нужен раздел api")
		}
		cfg.API.Listen = listen
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}
