package https

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Aralary/vps-monitoring/internal/client/domain"
	"github.com/Aralary/vps-monitoring/internal/protocol"
)

func TestNoTokenBeforeTrustOrAcrossRedirect(t *testing.T) {
	var requests, redirects atomic.Int32
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { redirects.Add(1) }))
	defer target.Close()
	origin := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Header.Get("Authorization") == "" {
			t.Error("missing authorization")
		}
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	origin.Config.ErrorLog = log.New(io.Discard, "", 0)
	origin.StartTLS()
	defer origin.Close()
	s := domain.Server{ID: "demo", URL: origin.URL, Token: strings.Repeat("x", 43)}
	client := New()
	defer client.Close()
	if result := client.Read(t.Context(), s, false); result.Status != domain.TLS || requests.Load() != 0 {
		t.Fatal("untrusted request reached handler")
	}
	client.client.Transport = origin.Client().Transport
	if result := client.Read(t.Context(), s, false); result.Status != domain.Invalid || requests.Load() != 1 || redirects.Load() != 0 {
		t.Fatal("redirect followed")
	}
}

func TestDecodeIsolatesFields(t *testing.T) {
	s := domain.Server{ID: "demo", Name: "Demo", URL: "https://private.invalid", Token: strings.Repeat("a", 43)}
	now := time.Now().UTC()
	raw := fmt.Sprintf(`{"sampled_at":%q,"cpu_percent":0,"memory":{"used_bytes":2,"total_bytes":1},
 "network":{"rx_bytes_per_sec":0,"tx_bytes_per_sec":-1},
 "xray":{"online_accounts":1,"established_tcp":0},
 "aliases":["private"],"extra_metrics":[{"id":"bad","value":"invalid"},
 {"id":"custom.value","label":"custom","unit":"s","view":"new","value":0,"sampled_at":%q},
 {"id":"custom.value","label":"duplicate"},{"id":"x","label":"bad percent","unit":"%%","value":200}]}`, now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
	result := decode(s, false, []byte(raw), now)
	m := result.Metrics
	if result.Status != domain.OK || m.Memory != nil || *m.CPUPercent != 0 || m.Network.TXBytesPerSec != nil || *m.Network.RXBytesPerSec != 0 ||
		m.Xray.OnlineAccounts != nil || *m.Xray.EstablishedTCP != 0 || len(m.ExtraMetrics) != 1 || m.ExtraMetrics[0].View != "number" {
		t.Fatal("valid fields should survive")
	}
	encoded, err := json.Marshal(result)
	if err != nil || strings.Contains(string(encoded), "private") || strings.Contains(string(encoded), s.Token) {
		t.Fatal("private fields in output")
	}
	if decode(s, false, []byte(raw), now.Add(protocol.MaxAge+1)).Status != domain.Stale {
		t.Fatal("stale reading accepted")
	}
	if decode(s, true, []byte(raw), now).Status != domain.Invalid {
		t.Fatal("metrics accepted as aliases")
	}
}

func TestOnlineRequiresConsistentCounts(t *testing.T) {
	now := time.Now().UTC()
	for _, tc := range []struct {
		count  int
		status domain.Status
	}{{0, domain.Invalid}, {1, domain.OK}, {2, domain.Invalid}} {
		raw := fmt.Sprintf(`{"accounts_sampled_at":%q,"online_accounts":%d,"aliases":["demo"],"unlabeled_count":0}`, now.Format(time.RFC3339Nano), tc.count)
		if got := decode(domain.Server{}, true, []byte(raw), now); got.Status != tc.status {
			t.Errorf("count %d status %v", tc.count, got.Status)
		}
	}
}
