// Package https fetches authenticated agent snapshots with a bounded lifetime.
package https

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/Aralary/vps-monitoring/internal/client/domain"
	"github.com/Aralary/vps-monitoring/internal/protocol"
)

const maxBody = 1 << 20

type Reader struct{ client *http.Client }

func New() *Reader {
	transport := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
		MaxResponseHeaderBytes: 16 << 10, IdleConnTimeout: 45 * time.Second, MaxIdleConnsPerHost: 1,
		TLSHandshakeTimeout: 4 * time.Second,
	}
	return &Reader{client: &http.Client{Timeout: 4 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}
func (r *Reader) Close() { r.client.CloseIdleConnections() }

func (r *Reader) Read(ctx context.Context, s domain.Server, online bool) domain.Result {
	endpoint := protocol.MetricsPath
	if online {
		endpoint = protocol.OnlinePath
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL+endpoint, nil)
	if err != nil || req.URL.Scheme != "https" || req.URL.User != nil {
		return s.Result(domain.Invalid)
	}
	req.Header.Set("Authorization", "Bearer "+s.Token)
	req.Header.Set("Accept", "application/json")
	response, err := r.client.Do(req)
	if err != nil {
		var cert *tls.CertificateVerificationError
		var record tls.RecordHeaderError
		if errors.As(err, &cert) || errors.As(err, &record) {
			return s.Result(domain.TLS)
		}
		return s.Result(domain.Offline)
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return s.Result(domain.Auth)
	case http.StatusForbidden:
		return s.Result(domain.Forbidden)
	case http.StatusServiceUnavailable:
		if online {
			return s.Result(domain.Unavailable)
		}
		return s.Result(domain.Stale)
	case http.StatusTooManyRequests:
		return s.Result(domain.Unavailable)
	default:
		return s.Result(domain.Invalid)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxBody+1))
	if err != nil {
		return s.Result(domain.Offline)
	}
	if len(data) > maxBody {
		return s.Result(domain.Invalid)
	}
	return decode(s, online, data, time.Now())
}
