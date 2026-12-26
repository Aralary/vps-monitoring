package https

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/Aralary/vps-monitoring/internal/client/domain"
)

func TestRejectUnencodableTimestamps(t *testing.T) {
	s := domain.Server{ID: "test"}
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	// Some versions of time.Time accept this offset on input but reject it
	// on output. It describes the same instant as now.
	const bad = "2026-01-02T00:00:00+24:00"
	for _, tc := range []struct {
		online bool
		raw    string
	}{
		{false, `{"sampled_at":%q,"cpu_percent":1}`},
		{true, `{"accounts_sampled_at":%q,"online_accounts":0,"aliases":[],"unlabeled_count":0}`},
	} {
		got := decode(s, tc.online, []byte(fmt.Sprintf(tc.raw, bad)), now)
		if got.Status != domain.Invalid {
			t.Errorf("online=%v: got status %v, want invalid", tc.online, got.Status)
		}
	}
}

func TestBadOptionalTimesDoNotBreakOtherResults(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	raw := `{"sampled_at":"2026-01-01T00:00:00Z","cpu_percent":1,
		"xray":{"accounts_sampled_at":"2026-01-02T00:00:00+24:00","online_accounts":2,"established_tcp":3},
		"extra_metrics":[
			{"id":"offset","label":"A","value":2,"sampled_at":"2026-01-02T00:00:00+24:00"},
			{"id":"later","label":"B","value":1,"sampled_at":"2026-01-01T00:00:01Z"},
			{"id":"later_null","label":"C","value":null,"sampled_at":"2026-01-01T00:00:01Z"},
			{"id":"current","label":"D","value":0,"sampled_at":"2026-01-01T00:00:00Z"},
			{"id":"older","label":"E","value":null,"sampled_at":"2025-12-30T00:00:00Z"},
			{"id":"missing","label":"F","value":null,"sampled_at":null}
		]}`
	got := decode(domain.Server{ID: "test"}, false, []byte(raw), now.Add(2*time.Second))
	if _, err := json.Marshal([]domain.Result{got}); err != nil {
		t.Fatal("one malformed timestamp broke the batch")
	}
	m := got.Metrics
	if got.Status != domain.OK || m == nil || m.Xray == nil || m.Xray.OnlineAccounts != nil ||
		m.Xray.AccountsSampledAt != nil || m.Xray.EstablishedTCP == nil || *m.Xray.EstablishedTCP != 3 {
		t.Fatal("invalid account time should clear only the account data")
	}
	if len(m.ExtraMetrics) != 3 || m.ExtraMetrics[0].ID != "current" ||
		m.ExtraMetrics[1].ID != "older" || m.ExtraMetrics[2].ID != "missing" {
		t.Fatal("incorrect filtering of additional metric timestamps")
	}
}

func TestAccountTimestampIsIndependentOfSystemRound(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	const raw = `{"sampled_at":"2025-12-31T23:59:58Z","cpu_percent":1,
		"xray":{"accounts_sampled_at":%q,"online_accounts":0,"established_tcp":0}}`
	for _, tc := range []struct {
		at                string
		hasTime, hasCount bool
	}{
		{"2026-01-01T00:00:00Z", true, true},
		{"2025-12-31T23:59:29Z", true, false},
		{"bad", false, false},
	} {
		got := decode(domain.Server{}, false, []byte(fmt.Sprintf(raw, tc.at)), now)
		if got.Status != domain.OK || got.Metrics == nil || got.Metrics.Xray == nil {
			t.Fatalf("account sample %q hid valid metrics", tc.at)
		}
		x := got.Metrics.Xray
		if (x.AccountsSampledAt != nil) != tc.hasTime || (x.OnlineAccounts != nil) != tc.hasCount || x.EstablishedTCP == nil {
			t.Errorf("incorrect account or TCP state for %q", tc.at)
		}
	}
}
