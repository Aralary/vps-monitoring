package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/Aralary/vps-monitoring/internal/strictjson"
)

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
	if !strictjson.UniqueFields(data, "aliases") {
		return errors.New("неверный JSON или повторяющиеся поля в файле настроек")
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
		case "network_interface":
			err = applyValue(raw, explicit["network-interface"], &cfg.NetworkInterface)
		case "xray":
			err = decodeSection(raw, &cfg.Xray)
		case "api":
			err = decodeSection(raw, &cfg.API)
		default:
			return errors.New("в файле настроек есть неизвестное поле")
		}
		if err != nil {
			return fmt.Errorf("неверное значение поля %s в файле настроек", key)
		}
	}
	return nil
}

func applyValue[T bool | int | string](raw json.RawMessage, overridden bool, dst *T) error {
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
