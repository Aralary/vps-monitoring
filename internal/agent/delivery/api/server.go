package api

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/Aralary/vps-monitoring/internal/agent/config"
)

// Serve opens a TLS listener only when an explicit, validated API configuration
// was provided. Never forward TLS diagnostics or peer addresses to stderr.
func Serve(ctx context.Context, cfg config.API, source Source, grace time.Duration) error {
	pair, err := tls.LoadX509KeyPair(cfg.Certificate, cfg.Key)
	if err != nil {
		return errors.New("не удалось загрузить сертификат и ключ HTTPS")
	}
	lc := net.ListenConfig{}
	ln, err := lc.Listen(ctx, "tcp", cfg.Listen)
	if err != nil {
		return errors.New("не удалось открыть адрес HTTPS")
	}
	srv := &http.Server{
		Handler:           newHandler(source, cfg.Tokens),
		TLSConfig:         &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{pair}},
		ReadHeaderTimeout: 4 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      5 * time.Second,
		IdleTimeout:       30 * time.Second,
		MaxHeaderBytes:    8192,
		ErrorLog:          log.New(io.Discard, "", 0),
	}
	done := make(chan error, 1)
	go func() { done <- srv.ServeTLS(ln, "", "") }()
	select {
	case <-done:
		return errors.New("сервер HTTPS завершился с ошибкой")
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), grace)
		defer cancel()
		if err := srv.Shutdown(shutdown); err != nil {
			_ = srv.Close()
			return errors.New("истекло время остановки HTTPS")
		}
		<-done
		return nil
	}
}
