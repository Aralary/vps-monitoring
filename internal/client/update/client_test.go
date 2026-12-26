package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (r roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return r(req) }

func fixture(t *testing.T, version string, content []byte) ([]byte, string) {
	t.Helper()
	public, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(content)
	m := Manifest{version, map[string]Asset{}}
	for _, name := range assets {
		m.Files[name] = Asset{int64(len(content)), hex.EncodeToString(digest[:])}
	}
	data, err := m.Sign(key)
	if err != nil {
		t.Fatal(err)
	}
	return data, base64.StdEncoding.EncodeToString(public)
}

func TestUpdate(t *testing.T) {
	for platform, name := range assets {
		t.Run(platform, func(t *testing.T) {
			target := "2.10.0"
			asset := []byte("test installer")
			data, key := fixture(t, target, asset)
			downloads := 0
			sent := asset
			network := roundTrip(func(req *http.Request) (*http.Response, error) {
				if req.Header.Get("Authorization") != "" || req.Method != "GET" {
					t.Fatal("unexpected request")
				}
				payload := data
				switch req.URL.String() {
				case releases + "latest/download/" + ManifestName:
				case releases + "download/v" + target + "/" + name:
					downloads++
					payload = sent
				default:
					t.Fatal("unexpected URL")
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(payload))}, nil
			})
			c := client{&http.Client{Transport: network}, key, platform}
			dir := t.TempDir()
			if result := c.run(t.Context(), "", ""); result.Status != "available" || result.Latest != target || result.Version != Version {
				t.Fatal(result)
			}
			for _, bad := range []string{"../../abc", "2.9.9", Version, "0.1.1", "v1.2.3", "1.02.3", "1.2.3-beta", "2.10.0/extra"} {
				if c.run(t.Context(), bad, dir).Status != "error" {
					t.Fatal("unconfirmed version")
				}
			}
			if downloads != 0 {
				t.Fatal("download without confirmation")
			}
			expected := filepath.Join(dir, "updates", target, name)
			for _, wrong := range [][]byte{[]byte("test installeX"), []byte("truncated"), append(bytes.Clone(asset), '!')} {
				sent = wrong
				if r := c.run(t.Context(), target, dir); r.Status != "error" || r.Path != "" {
					t.Fatal(r)
				}
				entries, err := os.ReadDir(filepath.Dir(expected))
				if err != nil || len(entries) != 0 {
					t.Fatal("left untrusted bytes in cache")
				}
			}
			sent = asset
			result := c.run(t.Context(), target, dir)
			if result.Status != "downloaded" || result.Path != expected || len(result.SHA256) != 64 {
				t.Fatal(result)
			}
			got, err := os.ReadFile(expected)
			if err != nil || !bytes.Equal(got, asset) {
				t.Fatal("wrong download")
			}
			data = bytes.Replace(data, []byte(target), []byte("2.11.0"), 1)
			if c.run(t.Context(), "", "").Status != "error" {
				t.Fatal("tampered manifest accepted")
			}
			data, c.key = fixture(t, Version, asset)
			if r := c.run(t.Context(), "", ""); r.Status != "current" || r.Latest != Version {
				t.Fatal(r)
			}
		})
	}
}

func TestInvalidManifest(t *testing.T) {
	data, key := fixture(t, Version, []byte("test"))
	_, other := fixture(t, Version, []byte("test"))
	if _, err := verify(data, other); err == nil {
		t.Fatal("unexpected signer")
	}
	for _, bad := range [][]byte{[]byte("{}"), append(bytes.Clone(data), '!'), append(bytes.Repeat([]byte(" "), maxManifestSize), data...), bytes.Replace(data, []byte(`"version":`), []byte(`"version":"invalid","version":`), 1)} {
		if _, err := verify(bad, key); err == nil {
			t.Fatal("invalid manifest accepted")
		}
	}
}

func TestVersion(t *testing.T) {
	for _, invalid := range []string{"v1.2.3", "1.2.3a", "1.2.3.4", "01.2.3", "-1.0.0", "1.+3.4", "1.1000.1", "1.2"} {
		if _, err := versionNumber(invalid); err == nil {
			t.Fatal(invalid)
		}
	}
	prev, _ := versionNumber("1.9.99")
	next, _ := versionNumber("1.10.0")
	if prev >= next {
		t.Fatal("numeric comparison")
	}
}

func TestRedirect(t *testing.T) {
	for _, address := range []string{"http://github.com/x", "https://github.com.other.invalid/", "https://user@github.com", "https://github.com:1234", "https://release-assets.githubusercontent.com/file"} {
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, address, nil)
		if err != nil {
			t.Fatal(err)
		}
		if (allowRedirect(req, nil) == nil) != strings.HasSuffix(address, ".com/file") {
			t.Fatal(address)
		}
	}
}
