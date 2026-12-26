// Package api serves cached metrics and a separately authorized online list.
package api

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/Aralary/vps-monitoring/internal/agent/config"
	"github.com/Aralary/vps-monitoring/internal/agent/delivery"
	"github.com/Aralary/vps-monitoring/internal/agent/domain"
	"github.com/Aralary/vps-monitoring/internal/protocol"
)

type Source interface {
	Snapshot() domain.Snapshot
	Online() (domain.Online, bool)
}

type permission struct {
	digest []byte
	online bool
}

type handler struct {
	source Source
	tokens []permission
	now    func() time.Time
	limit  limiter
}

func newHandler(source Source, grants []config.Permission) *handler {
	h := &handler{source: source, now: time.Now}
	for _, g := range grants {
		digest, err := hex.DecodeString(g.SHA256)
		if err == nil && len(digest) == sha256.Size {
			h.tokens = append(h.tokens, permission{digest, g.Online})
		}
	}
	return h
}

func (h *handler) authorize(r *http.Request) (bool, bool) {
	values := r.Header.Values("Authorization")
	if len(values) != 1 {
		return false, false
	}
	kind, token, ok := strings.Cut(values[0], " ")
	if !ok || !strings.EqualFold(kind, "Bearer") || !protocol.ValidToken(token) {
		return false, false
	}
	sum := sha256.Sum256([]byte(token))
	allowed, online := false, false
	for _, p := range h.tokens {
		if subtle.ConstantTimeCompare(p.digest, sum[:]) == 1 {
			allowed, online = true, p.online
		}
	}
	return allowed, online
}

func stale(at, now time.Time, age time.Duration) bool {
	return at.IsZero() || at.After(now) || now.Sub(at) > age
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.TLS == nil || r.URL.RawQuery != "" || r.URL.ForceQuery || r.ContentLength != 0 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	now := h.now()
	if !h.limit.allow(r.RemoteAddr, now) {
		w.Header().Set("Retry-After", "10")
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	ok, online := h.authorize(r)
	if !ok {
		w.Header().Set("WWW-Authenticate", "Bearer")
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	var out any
	switch r.URL.EscapedPath() {
	case protocol.MetricsPath:
		s := h.source.Snapshot()
		if stale(s.SampledAt, h.now(), protocol.MaxAge) {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		out = delivery.Metrics(s)
	case protocol.OnlinePath:
		if !online {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		o, ok := h.source.Online()
		if !ok || stale(o.SampledAt, h.now(), protocol.OnlineMaxAge) {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		out = delivery.Online(o)
	default:
		w.WriteHeader(http.StatusNotFound)
		return
	}
	payload, err := json.Marshal(out)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(payload)
}

// Limit bursts per peer with a bounded table. Ignore forwarded address headers.
type limiter struct {
	mu    sync.Mutex
	until time.Time
	peers map[netip.Addr]int
}

func (l *limiter) allow(peer string, now time.Time) bool {
	addr, err := netip.ParseAddrPort(peer)
	if err != nil {
		return false
	}
	ip := addr.Addr().Unmap()
	l.mu.Lock()
	defer l.mu.Unlock()
	if !now.Before(l.until) {
		l.peers = make(map[netip.Addr]int)
		l.until = now.Add(10 * time.Second)
	}
	n, found := l.peers[ip]
	if n >= 30 || (!found && len(l.peers) >= 4096) {
		return false
	}
	l.peers[ip] = n + 1
	return true
}
