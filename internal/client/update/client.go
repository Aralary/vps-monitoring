package update

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

const releases = "https://github.com/Aralary/vps-monitoring/releases/"

type Result struct {
	Status  string `json:"status"`
	Version string `json:"version"`
	Latest  string `json:"latest,omitempty"`
	Path    string `json:"path,omitempty"`
	SHA256  string `json:"sha256,omitempty"`
}

type client struct {
	http     *http.Client
	key      string
	platform string
}

func allowRedirect(req *http.Request, via []*http.Request) error {
	if len(via) > 4 || req.URL.Scheme != "https" || req.URL.User != nil {
		return errInvalid
	}
	switch req.URL.Host {
	case "github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com":
		return nil
	}
	return errInvalid
}

func newClient() client {
	transport := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, DisableCompression: true,
		TLSHandshakeTimeout: 10 * time.Second, ResponseHeaderTimeout: 15 * time.Second, IdleConnTimeout: 15 * time.Second}
	return client{&http.Client{Transport: transport, CheckRedirect: allowRedirect}, PublicKey, runtime.GOOS}
}

func (c client) get(ctx context.Context, path string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releases+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("User-Agent", "VPS-Monitoring/"+Version)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, errInvalid
	}
	return resp.Body, nil
}

func (c client) latest(ctx context.Context) (Manifest, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	body, err := c.get(ctx, "latest/download/"+ManifestName)
	if err != nil {
		return Manifest{}, err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, maxManifestSize+1))
	if err != nil {
		return Manifest{}, err
	}
	return verify(data, c.key)
}

func failure() Result { return Result{Status: "error", Version: Version} }

// Check is invoked explicitly by the user, never by the metrics polling loop.
func Check(ctx context.Context) Result {
	c := newClient()
	defer c.http.CloseIdleConnections()
	return c.run(ctx, "", "")
}

// Download rechecks the signed version after user confirmation. Never substitute
// a newer target if a release was published while the prompt was open.
func Download(ctx context.Context, version, androidCache string) Result {
	if version == "" {
		return failure()
	}
	if runtime.GOOS != "android" {
		cache, err := os.UserCacheDir()
		if err != nil {
			return failure()
		}
		name := "vps-monitoring"
		if runtime.GOOS == "windows" {
			name = "VpsMonitor"
		}
		androidCache = filepath.Join(cache, name)
	}
	c := newClient()
	defer c.http.CloseIdleConnections()
	return c.run(ctx, version, androidCache)
}

func (c client) run(ctx context.Context, requested, dir string) Result {
	name := AssetName(c.platform)
	if name == "" || (c.platform != "android" && runtime.GOARCH != "amd64") {
		return failure()
	}
	current, err := versionNumber(Version)
	if err != nil {
		return failure()
	}
	if requested != "" {
		target, err := versionNumber(requested)
		if err != nil || target <= current || !filepath.IsAbs(dir) {
			return failure()
		}
	}
	release, err := c.latest(ctx)
	if err != nil {
		return failure()
	}
	newest, _ := versionNumber(release.Version)
	result := Result{Status: "current", Version: Version, Latest: release.Version}
	if requested == "" {
		if newest > current {
			result.Status = "available"
		}
		return result
	}
	if requested != release.Version {
		return failure()
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	body, err := c.get(ctx, "download/v"+requested+"/"+name)
	if err != nil {
		return failure()
	}
	defer body.Close()
	asset := release.Files[name]
	path, err := save(body, dir, requested, name, asset)
	if err != nil {
		return failure()
	}
	result.Status = "downloaded"
	result.Path = path
	result.SHA256 = asset.SHA256
	return result
}

// No executable bit, shell command or path from a release is accepted.
func save(body io.Reader, root, version, name string, asset Asset) (string, error) {
	dir := root
	for _, part := range []string{"", "updates", version} {
		dir = filepath.Join(dir, part)
		if err := os.MkdirAll(dir, 0700); err != nil {
			return "", err
		}
		info, err := os.Lstat(dir)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return "", errInvalid
		}
	}
	out, err := os.CreateTemp(dir, ".download-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(out.Name())
	h := sha256.New()
	size, err := io.Copy(io.MultiWriter(out, h), io.LimitReader(body, asset.Size+1))
	closeErr := out.Close()
	if err != nil || closeErr != nil || size != asset.Size || hex.EncodeToString(h.Sum(nil)) != asset.SHA256 {
		return "", errInvalid
	}
	dst := filepath.Join(dir, name)
	if err := os.Rename(out.Name(), dst); err != nil {
		return "", err
	}
	return dst, nil
}
