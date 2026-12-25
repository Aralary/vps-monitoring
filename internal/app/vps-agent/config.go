package vpsagent

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"
)

// Config contains the validated runtime settings of one agent.
type Config struct {
	Once            bool
	Count           int
	Interval        time.Duration
	Timeout         time.Duration
	ShutdownTimeout time.Duration
}

func (cfg Config) validate() error {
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
	}
	return nil
}

// ParseFlags resolves explicit flags over a JSON file over built-in defaults.
// Help is written only on an explicit request and reported as flag.ErrHelp.
func ParseFlags(args []string, help io.Writer) (Config, error) {
	var cfg Config
	var path string
	flags := flag.NewFlagSet("vps-agent", flag.ContinueOnError)
	// Default diagnostics can echo private arguments or paths.
	flags.SetOutput(io.Discard)
	flags.StringVar(&path, "config", "", "путь к файлу настроек JSON")
	flags.BoolVar(&cfg.Once, "once", false, "дождаться всех модулей и вывести один снимок")
	flags.IntVar(&cfg.Count, "count", 0, "число снимков при периодическом опросе (0 без ограничения)")
	flags.DurationVar(&cfg.Interval, "interval", 2*time.Second, "интервал между замерами")
	flags.DurationVar(&cfg.Timeout, "timeout", time.Second, "максимальная длительность одного замера")
	flags.DurationVar(&cfg.ShutdownTimeout, "shutdown-timeout", 5*time.Second, "сколько ждать завершения работы")

	err := flags.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(help, "vps-agent [параметры]")
		fmt.Fprintln(help, "Выводит один снимок JSON на строку. Флаги имеют приоритет над файлом настроек.")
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
	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (cfg *Config) loadFile(path string, explicit map[string]bool) error {
	file, err := os.Open(path)
	if err != nil {
		return errors.New("не удалось открыть файл настроек")
	}
	defer file.Close()

	const maxSize = 64 << 10
	data, err := io.ReadAll(io.LimitReader(file, maxSize+1))
	if err != nil || len(data) > maxSize {
		return errors.New("не удалось прочитать файл настроек. Максимальный размер 64 КиБ")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil || fields == nil {
		return errors.New("в файле настроек ожидается один объект JSON")
	}
	for key, raw := range fields {
		var err error
		switch key {
		case "once":
			err = applyValue(raw, explicit[key], &cfg.Once)
		case "count":
			err = applyValue(raw, explicit[key], &cfg.Count)
		case "interval":
			err = applyDuration(raw, explicit[key], &cfg.Interval)
		case "timeout":
			err = applyDuration(raw, explicit[key], &cfg.Timeout)
		case "shutdown_timeout":
			err = applyDuration(raw, explicit["shutdown-timeout"], &cfg.ShutdownTimeout)
		default:
			return errors.New("в файле настроек есть неизвестное поле")
		}
		if err != nil {
			return fmt.Errorf("неверное значение поля %s в файле настроек", key)
		}
	}
	return nil
}

func applyValue[T bool | int](raw json.RawMessage, overridden bool, dst *T) error {
	var value *T
	if err := json.Unmarshal(raw, &value); err != nil || value == nil {
		return errors.New("invalid value")
	}
	if !overridden {
		*dst = *value
	}
	return nil
}

func applyDuration(raw json.RawMessage, overridden bool, dst *time.Duration) error {
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return err
	}
	d, err := time.ParseDuration(text)
	if err == nil && !overridden {
		*dst = d
	}
	return err
}
