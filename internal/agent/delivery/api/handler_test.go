package api

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Aralary/vps-monitoring/internal/agent/config"
	"github.com/Aralary/vps-monitoring/internal/agent/domain"
	"github.com/Aralary/vps-monitoring/internal/protocol"
)

type stub struct {
	at    time.Time
	reads int
}

func (s *stub) Snapshot() domain.Snapshot {
	return domain.Snapshot{SampledAt: s.at, System: &domain.System{}}
}
func (s *stub) Online() (domain.Online, bool) {
	s.reads++
	return domain.Online{SampledAt: s.at, Aliases: []string{"private-label"}}, true
}

func grant(secret string, online bool) config.Permission {
	sum := sha256.Sum256([]byte(secret))
	return config.Permission{SHA256: hex.EncodeToString(sum[:]), Online: online}
}

func TestTLSAuthorizationAndFreshness(t *testing.T) {
	basic := strings.Repeat("a", 43)
	elevated := strings.Repeat("b", 43)
	data := &stub{at: time.Now()}
	handler := newHandler(data, []config.Permission{grant(basic, false), grant(elevated, true)})
	ts := httptest.NewTLSServer(handler)
	defer ts.Close()
	for _, tc := range []struct {
		path, secret string
		want         int
	}{
		{protocol.MetricsPath, "", 401}, {protocol.MetricsPath, strings.Repeat("c", 43), 401},
		{protocol.OnlinePath, basic, 403}, {protocol.MetricsPath, basic, 200},
		{protocol.MetricsPath, elevated, 200}, {protocol.OnlinePath, elevated, 200},
		{"/missing", basic, 404}, {protocol.MetricsPath + "?secret=bad", basic, 400},
	} {
		r, err := http.NewRequestWithContext(t.Context(), "GET", ts.URL+tc.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if tc.secret != "" {
			r.Header.Set("Authorization", "Bearer "+tc.secret)
		}
		response, err := ts.Client().Do(r)
		if err != nil {
			t.Fatal("TLS request failed")
		}
		body, err := io.ReadAll(response.Body)
		response.Body.Close()
		private := tc.path == protocol.OnlinePath && tc.want == 200
		if err != nil || response.StatusCode != tc.want || response.Header.Get("Cache-Control") != "no-store" || strings.Contains(string(body), "private-label") != private {
			t.Fatalf("expected %d, received %d or invalid body/cache", tc.want, response.StatusCode)
		}
	}
	ts.Close()
	if data.reads != 1 {
		t.Fatal("unauthorized account lookup")
	}
	handler.now = func() time.Time { return data.at.Add(time.Minute) }
	for _, path := range []string{protocol.MetricsPath, protocol.OnlinePath} {
		r := httptest.NewRequest(http.MethodGet, "https://demo.invalid"+path, nil)
		r.Header.Set("Authorization", "Bearer "+elevated)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != 503 || w.Body.Len() != 0 {
			t.Fatal("returned stale data")
		}
	}
}

func TestBurstLimitAndInvalidRequests(t *testing.T) {
	h := newHandler(&stub{at: time.Now()}, nil)
	now := time.Now()
	h.now = func() time.Time { return now }
	code := func(method, url string) int {
		r := httptest.NewRequest(method, url, nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	const url = "https://example.invalid/"
	if code("GET", "http://example.invalid/") != 400 || code("POST", url) != 405 {
		t.Fatal("bad transport or method accepted")
	}
	for range 29 {
		if code("GET", url) != 401 {
			t.Fatal("unexpected throttle")
		}
	}
	if code("GET", url) != 429 {
		t.Fatal("did not throttle")
	}
	now = now.Add(10 * time.Second)
	if code("GET", url) != 401 {
		t.Fatal("throttle did not expire")
	}
}
