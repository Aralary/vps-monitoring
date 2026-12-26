// Package https fetches authenticated agent snapshots with a bounded lifetime.
package https

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/Aralary/vps-monitoring/internal/client/domain"
	"github.com/Aralary/vps-monitoring/internal/protocol"
)

const maxBody = 1 << 20

type Reader struct {
	client *http.Client
	pinned map[pinnedRoute]*http.Client
}

// Keep connection reuse scoped to a profile and its exact trust and routing policy.
type pinnedRoute struct {
	id   string
	leaf *x509.Certificate
	port uint16
}

func route(s domain.Server) pinnedRoute {
	return pinnedRoute{s.ID, s.Certificate, s.LocalForwardPort}
}

func New(servers ...domain.Server) *Reader {
	r := &Reader{client: newClient(nil, 0), pinned: make(map[pinnedRoute]*http.Client)}
	for _, s := range servers {
		if s.Certificate != nil {
			r.pinned[route(s)] = newClient(s.Certificate, s.LocalForwardPort)
		}
	}
	return r
}

var errWrongLeaf = errors.New("unexpected server certificate")

func newClient(leaf *x509.Certificate, forwardPort uint16) *http.Client {
	cfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if leaf != nil {
		// Exclusive trust per profile. TLS still verifies the SAN, time and usage.
		cfg.RootCAs = x509.NewCertPool()
		cfg.RootCAs.AddCert(leaf)
		cfg.VerifyConnection = func(state tls.ConnectionState) error {
			if len(state.PeerCertificates) == 0 || !leaf.Equal(state.PeerCertificates[0]) {
				return errWrongLeaf
			}
			return nil
		}
	}
	transport := &http.Transport{TLSClientConfig: cfg,
		MaxResponseHeaderBytes: 16 << 10, IdleConnTimeout: 45 * time.Second, MaxIdleConnsPerHost: 1,
		TLSHandshakeTimeout: 4 * time.Second,
	}
	if forwardPort != 0 {
		// The original URL remains the authority for Host and TLS verification.
		// Never fall back to a direct connection when the local tunnel is down.
		address := net.JoinHostPort("127.0.0.1", strconv.Itoa(int(forwardPort)))
		dialer := &net.Dialer{Timeout: 4 * time.Second}
		transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "tcp4", address)
		}
	}
	return &http.Client{Timeout: 4 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (r *Reader) Close() {
	r.client.CloseIdleConnections()
	for _, c := range r.pinned {
		c.CloseIdleConnections()
	}
}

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
	client := r.client
	if s.Certificate != nil || s.LocalForwardPort != 0 {
		client = r.pinned[route(s)]
		if client == nil {
			return s.Result(domain.Invalid)
		}
	}
	response, err := client.Do(req)
	if err != nil {
		var cert *tls.CertificateVerificationError
		var record tls.RecordHeaderError
		if errors.As(err, &cert) || errors.As(err, &record) || errors.Is(err, errWrongLeaf) {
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
