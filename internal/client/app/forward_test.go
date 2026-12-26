package app_test

import (
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Aralary/vps-monitoring/internal/client/app"
	"github.com/Aralary/vps-monitoring/internal/client/config"
	"github.com/Aralary/vps-monitoring/internal/client/domain"
)

func forwarded(id, origin string, leaf *tls.Certificate, port string) string {
	return strings.TrimSuffix(profile(id, origin, leaf), "}") + `,"local_forward_port":` + port + "}"
}

func testPort(t *testing.T, endpoint string) string {
	t.Helper()
	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() != "127.0.0.1" || u.Port() == "" {
		t.Fatal("expected an IPv4 loopback test endpoint")
	}
	return u.Port()
}

func TestLocalForwardTrustAndIsolation(t *testing.T) {
	// The TLS identity is an IPv6 literal. Only TCP uses the IPv4 loopback.
	origin := "https://[::1]"
	ipv6 := func(c *x509.Certificate) { c.IPAddresses = []net.IP{net.IPv6loopback} }
	a, b := testLeaf(t, ipv6), testLeaf(t, ipv6)
	var hitsA, hitsB atomic.Int32
	endpointA, endpointB := testEndpoint(t, a, &hitsA), testEndpoint(t, b, &hitsB)
	portA, portB := testPort(t, endpointA), testPort(t, endpointB)
	settings := `{"servers":[` + strings.Join([]string{
		forwarded("a", origin, &a, portA), forwarded("b", origin, &b, portB),
		forwarded("c", origin, &a, portB),    // wrong certificate
		forwarded("d", endpointA, &a, portA), // wrong SAN
	}, ",") + "]}"
	client, err := app.Open(strings.NewReader(settings), false)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	for range 2 {
		rows := client.Once(t.Context())
		for i, want := range []domain.Status{domain.OK, domain.OK, domain.TLS, domain.TLS} {
			if rows[i].Status != want {
				t.Fatalf("profile %d got %s, want %s", i, rows[i].Status, want)
			}
		}
	}
	if hitsA.Load() != 2 || hitsB.Load() != 2 {
		t.Fatal("forwarded request reached an unexpected server")
	}
}

func TestLocalForwardNoDirectFallback(t *testing.T) {
	leaf := testLeaf(t, nil)
	var hits atomic.Int32
	direct := testEndpoint(t, leaf, &hits)
	tunnel := httptest.NewServer(http.NotFoundHandler())
	port := testPort(t, tunnel.URL)
	tunnel.Close()
	settings := `{"servers":[` + forwarded("a", direct, &leaf, port) + "]}"
	client, err := app.Open(strings.NewReader(settings), false)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if got := client.Once(t.Context())[0].Status; got != domain.Offline || hits.Load() != 0 {
		t.Fatalf("lost tunnel, status %s, direct requests %d", got, hits.Load())
	}
}

func TestLocalForwardPortValidation(t *testing.T) {
	leaf := testLeaf(t, nil)
	parse := func(cert *tls.Certificate, port string) error {
		row := forwarded("a", "https://test.invalid", cert, port)
		_, err := config.Parse(strings.NewReader(`{"servers":[` + row + "]}"))
		return err
	}
	if parse(nil, "1") != config.ErrConfig {
		t.Fatal("forwarding without a pinned certificate")
	}
	for _, invalid := range []string{"0", "-1", "65536", "1.5", "1e2", "null", "true", "[]", "{}", `"1"`, `1,"Local_Forward_Port":2`} {
		if parse(&leaf, invalid) != config.ErrConfig {
			t.Fatal("invalid port accepted")
		}
	}
	for _, valid := range []string{"1", "65535"} {
		if parse(&leaf, valid) != nil {
			t.Fatal("valid port rejected")
		}
	}
}
