// Package update verifies public release metadata and downloads native installers.
// It has no access to monitoring configuration, server tokens or account names.
package update

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/Aralary/vps-monitoring/internal/strictjson"
)

const (
	Version         = "1.0.1"
	PublicKey       = "c5oJNXj2Yze1SxIqN+CNThAKsUPYzRpX/TWungM5OpA="
	ManifestName    = "updates.json"
	MaxAssetSize    = 256 << 20
	maxManifestSize = 16 << 10
)

var assets = map[string]string{
	"windows": "VpsMonitor-Setup.exe",
	"linux":   "gnome-shell-extension-vps-monitoring.x86_64.rpm",
	"android": "vps-monitoring-android.apk",
}

func AssetName(platform string) string { return assets[platform] }

type Asset struct {
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type Manifest struct {
	Version string           `json:"version"`
	Files   map[string]Asset `json:"files"`
}

type envelope struct {
	Release   json.RawMessage `json:"release"`
	Signature []byte          `json:"signature"`
}

var errInvalid = errors.New("invalid release")

// Stable versions only. Match the three numeric fields used by Android versionCode.
func versionNumber(v string) (int, error) {
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return 0, errInvalid
	}
	n := 0
	for _, part := range parts {
		i, err := strconv.Atoi(part)
		if err != nil || i < 0 || i >= 1000 || strconv.Itoa(i) != part {
			return 0, errInvalid
		}
		n = n*1000 + i
	}
	return n, nil
}

func (m Manifest) valid() bool {
	if _, err := versionNumber(m.Version); err != nil || len(m.Files) != len(assets) {
		return false
	}
	for _, name := range assets {
		a := m.Files[name]
		if a.Size < 1 || a.Size > MaxAssetSize || len(a.SHA256) != sha256.Size*2 {
			return false
		}
		if _, err := hex.DecodeString(a.SHA256); err != nil || a.SHA256 != strings.ToLower(a.SHA256) {
			return false
		}
	}
	return true
}

func (m Manifest) Sign(key ed25519.PrivateKey) ([]byte, error) {
	if !m.valid() || len(key) != ed25519.PrivateKeySize {
		return nil, errInvalid
	}
	b, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	return json.Marshal(envelope{b, ed25519.Sign(key, b)})
}

func verify(data []byte, publicKey string) (Manifest, error) {
	var e envelope
	var m Manifest
	key, err := base64.StdEncoding.DecodeString(publicKey)
	if err != nil || len(key) != ed25519.PublicKeySize || len(data) > maxManifestSize ||
		!strictjson.UniqueFields(data, "") || decode(data, &e) != nil || !ed25519.Verify(key, e.Release, e.Signature) ||
		decode(e.Release, &m) != nil || !m.valid() {
		return Manifest{}, errInvalid
	}
	return m, nil
}

func decode(data []byte, dest any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	return d.Decode(dest)
}
