// Package cli parses command-line options without echoing private input.
package cli

import (
	"errors"
	"flag"
	"io"
	"time"
)

type Options struct {
	ConfigPath     string
	Demo           bool
	Once           bool
	Interval       time.Duration
	Online         string
	NewToken       string
	CheckUpdate    bool
	DownloadUpdate string
}

var ErrUsage = errors.New("неверные параметры. Запустите vps-client -help")

func Parse(args []string, help io.Writer) (Options, error) {
	var o Options
	f := flag.NewFlagSet("vps-client", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	f.StringVar(&o.ConfigPath, "config", "", "приватный файл серверов или - для чтения JSON из stdin до EOF")
	f.BoolVar(&o.Demo, "demo", false, "два вымышленных сервера без сетевых запросов")
	f.BoolVar(&o.Once, "once", false, "получить один снимок каждой VPS")
	f.DurationVar(&o.Interval, "interval", 5*time.Second, "интервал опроса")
	f.StringVar(&o.Online, "online", "", "показать список активных аккаунтов выбранной VPS один раз")
	f.StringVar(&o.NewToken, "new-token", "", "записать пару токен и отпечаток в новый приватный файл")
	f.BoolVar(&o.CheckUpdate, "check-update", false, "проверить версию клиента")
	f.StringVar(&o.DownloadUpdate, "download-update", "", "скачать и проверить пакет выбранной версии")
	err := f.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		f.SetOutput(help)
		f.PrintDefaults()
		return Options{}, err
	}
	if err != nil || f.NArg() != 0 {
		return Options{}, ErrUsage
	}
	updateFlag := false
	f.Visit(func(item *flag.Flag) {
		if item.Name == "check-update" || item.Name == "download-update" {
			updateFlag = true
		}
	})
	if updateFlag {
		if len(args) > 2 || f.NFlag() != 1 || (!o.CheckUpdate && o.DownloadUpdate == "") {
			return Options{}, ErrUsage
		}
		return o, nil
	}
	if o.NewToken != "" && f.NFlag() == 1 {
		return o, nil
	}
	if o.NewToken != "" || o.Demo == (o.ConfigPath != "") || o.Interval < time.Second || o.Interval > 24*time.Hour || o.Online != "" && o.Once {
		return Options{}, ErrUsage
	}
	return o, nil
}
