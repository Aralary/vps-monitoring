package app_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Aralary/vps-monitoring/internal/client/app"
	"github.com/Aralary/vps-monitoring/internal/client/config"
	"github.com/Aralary/vps-monitoring/internal/client/domain"
)

func testLeaf(t *testing.T, mutate func(*x509.Certificate)) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	cert := &x509.Certificate{
		SerialNumber: big.NewInt(1), NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour),
		BasicConstraintsValid: true, IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback},
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	if mutate != nil {
		mutate(cert)
	}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func testEndpoint(t *testing.T, cert tls.Certificate, hits *atomic.Int32) string {
	t.Helper()
	s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Header.Get("Authorization") == "" {
			t.Error("authorization missing")
		}
		fmt.Fprintf(w, `{"sampled_at":%q,"cpu_percent":12}`, time.Now().UTC().Format(time.RFC3339Nano))
	}))
	s.Config.ErrorLog = log.New(io.Discard, "", 0)
	s.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	s.StartTLS()
	t.Cleanup(s.Close)
	return s.URL
}

func profile(id, url string, cert *tls.Certificate) string {
	row := map[string]string{"id": id, "name": id, "url": url, "token": strings.Repeat(id, 43)}
	if cert != nil {
		row["certificate_der"] = base64.StdEncoding.EncodeToString(cert.Certificate[0])
	}
	b, _ := json.Marshal(row)
	return string(b)
}

func TestProfileTrustIsolated(t *testing.T) {
	a, b := testLeaf(t, nil), testLeaf(t, nil)
	var hitsA, hitsB atomic.Int32
	urlA, urlB := testEndpoint(t, a, &hitsA), testEndpoint(t, b, &hitsB)
	// Deliberately use the same endpoint with three different trust policies.
	settings := `{"servers":[` + strings.Join([]string{
		profile("a", urlA, &a), profile("b", urlB, &b),
		profile("c", urlA, &b), profile("d", urlA, nil),
	}, ",") + "]}"
	client, err := app.Open(strings.NewReader(settings), false)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	for range 2 {
		results := client.Once(t.Context())
		for i, want := range []domain.Status{domain.OK, domain.OK, domain.TLS, domain.TLS} {
			if results[i].Status != want {
				t.Fatalf("profile %d got %s, want %s", i, results[i].Status, want)
			}
		}
	}
	if hitsA.Load() != 2 || hitsB.Load() != 2 {
		t.Fatal("HTTP request reached a server before verifying its profile")
	}
}

func TestProfileTrustPreservesTLSChecks(t *testing.T) {
	for name, mutate := range map[string]func(*x509.Certificate){
		"wrong SAN":   func(c *x509.Certificate) { c.IPAddresses = nil; c.DNSNames = []string{"test.invalid"} },
		"expired":     func(c *x509.Certificate) { c.NotAfter = time.Now().Add(-time.Minute) },
		"client only": func(c *x509.Certificate) { c.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth} },
	} {
		t.Run(name, func(t *testing.T) {
			leaf := testLeaf(t, mutate)
			var hits atomic.Int32
			url := testEndpoint(t, leaf, &hits)
			client, err := app.Open(strings.NewReader(`{"servers":[`+profile("a", url, &leaf)+"]}"), false)
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			if got := client.Once(t.Context())[0].Status; got != domain.TLS || hits.Load() != 0 {
				t.Fatalf("invalid server identity, status %s, requests %d", got, hits.Load())
			}
		})
	}
}

func TestInvalidCertificateNeverDefaultsToSystemTrust(t *testing.T) {
	ca := testLeaf(t, func(c *x509.Certificate) { c.IsCA = true; c.KeyUsage |= x509.KeyUsageCertSign })
	leaf := testLeaf(t, nil).Certificate[0]
	encoded := base64.StdEncoding.EncodeToString(leaf)
	pair := base64.StdEncoding.EncodeToString(append(leaf, leaf...))
	prefix := `{"servers":[` + strings.TrimSuffix(profile("a", "https://demo.invalid", nil), "}") + `,"certificate_der":`
	for _, field := range []string{
		`""`, "null", "0", "false", "{}", "[]", `"not-base64"`, `"YXNk"`,
		`"` + base64.StdEncoding.EncodeToString(ca.Certificate[0]) + `"`, `"` + pair + `"`,
		`null,"Certificate_Der":"` + encoded + `"`, `"` + encoded + `\n"`,
	} {
		if _, err := config.Parse(strings.NewReader(prefix + field + "}]}")); err != config.ErrConfig {
			t.Fatal("invalid certificate profile was not rejected with a generic error")
		}
	}
}
