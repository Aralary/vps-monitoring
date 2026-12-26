package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Aralary/vps-monitoring/internal/client/config"
	"github.com/Aralary/vps-monitoring/internal/client/delivery/cli"
	"github.com/Aralary/vps-monitoring/internal/client/domain"
	"github.com/Aralary/vps-monitoring/internal/client/update"
)

func Start() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	done := make(chan error, 1)
	go func() { done <- Run(ctx, os.Args[1:], os.Stdout) }()
	var err error
	select {
	case err = <-done:
	case <-ctx.Done():
		// Restore the second interrupt and bound cleanup of blocked UI pipes.
		stop()
		select {
		case <-done:
			return
		case <-time.After(5 * time.Second):
			os.Exit(1)
		}
	}
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "vps-client:", err)
		if errors.Is(err, config.ErrConfig) || errors.Is(err, cli.ErrUsage) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

func Run(ctx context.Context, args []string, out io.Writer) error {
	return run(ctx, args, os.Stdin, out)
}

func run(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	o, err := cli.Parse(args, out)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil {
		return err
	}
	if o.CheckUpdate {
		return json.NewEncoder(out).Encode(update.Check(ctx))
	}
	if o.DownloadUpdate != "" {
		return json.NewEncoder(out).Encode(update.Download(ctx, o.DownloadUpdate, ""))
	}
	if o.NewToken != "" {
		return generate(o.NewToken)
	}
	var file *os.File
	if !o.Demo && o.ConfigPath != "-" {
		file, err = os.Open(o.ConfigPath)
		if err != nil {
			return config.ErrConfig
		}
		in = file
	}
	// Both sources pass through the same bounded parser. Hash the original
	// bytes so separate desktop requests can verify the same settings.
	hash := sha256.New()
	c, err := Open(io.TeeReader(in, hash), o.Demo)
	if file != nil {
		file.Close()
	}
	if err != nil {
		return err
	}
	defer c.Close()
	revision := "demo"
	if !o.Demo {
		revision = hex.EncodeToString(hash.Sum(nil)[:16])
	}
	encoder := json.NewEncoder(out)
	write := func(result domain.Result) error {
		frame := struct {
			domain.Result
			Revision string `json:"revision"`
		}{result, revision}
		if encoder.Encode(frame) != nil {
			return errors.New("не удалось передать результат")
		}
		return nil
	}
	if o.Online != "" {
		result, err := c.Lookup(ctx, o.Online)
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return nil
		}
		return write(result)
	}
	if o.Once {
		for _, result := range c.Once(ctx) {
			if ctx.Err() != nil {
				return nil
			}
			if err := write(result); err != nil {
				return err
			}
		}
		return nil
	}
	return c.Stream(ctx, o.Interval, write)
}

// generate creates new files only. The secret never passes through stdout.
func generate(path string) error {
	var entropy [32]byte
	rand.Read(entropy[:])
	secret := base64.RawURLEncoding.EncodeToString(entropy[:])
	digest := sha256.Sum256([]byte(secret))
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return errors.New("не удалось создать новый файл токена")
	}
	err = json.NewEncoder(f).Encode(map[string]string{"token": secret, "sha256": hex.EncodeToString(digest[:])})
	if f.Close() != nil || err != nil {
		return errors.New("не удалось сохранить токен")
	}
	return nil
}
