// Command release signs the three reviewed installers on the owner's offline machine.
package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Aralary/vps-monitoring/internal/client/update"
)

func main() {
	key := flag.String("key", "", "private seed outside the repository")
	initKey := flag.Bool("init", false, "create a new signing key, print only its public key")
	dir := flag.String("dir", "", "directory with all three reviewed installers")
	flag.Parse()
	if *key == "" || *initKey == (*dir != "") || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*key, *dir); err != nil {
		fmt.Fprintln(os.Stderr, "Release operation failed. Check key, package names, sizes and existing output.")
		os.Exit(1)
	}
}

func run(keyPath, dir string) error {
	if dir == "" {
		pub, key, err := ed25519.GenerateKey(nil)
		if err != nil {
			return err
		}
		if err := writeNew(keyPath, key.Seed()); err != nil {
			return err
		}
		fmt.Println(base64.StdEncoding.EncodeToString(pub))
		return nil
	}
	seed, err := os.ReadFile(keyPath)
	if err != nil || len(seed) != ed25519.SeedSize {
		return errors.New("key")
	}
	key := ed25519.NewKeyFromSeed(seed)
	if base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey)) != update.PublicKey {
		return errors.New("wrong key")
	}
	m := update.Manifest{Version: update.Version, Files: map[string]update.Asset{}}
	for _, platform := range []string{"windows", "linux", "android"} {
		name := update.AssetName(platform)
		asset, err := inspect(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		m.Files[name] = asset
	}
	signed, err := m.Sign(key)
	if err != nil {
		return err
	}
	return writeNew(filepath.Join(dir, update.ManifestName), signed)
}

func inspect(path string) (update.Asset, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > update.MaxAssetSize {
		return update.Asset{}, errors.New("bad asset")
	}
	file, err := os.Open(path)
	if err != nil {
		return update.Asset{}, err
	}
	defer file.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, file)
	if err != nil || size != info.Size() {
		return update.Asset{}, errors.New("invalid size")
	}
	return update.Asset{Size: size, SHA256: hex.EncodeToString(hash.Sum(nil))}, nil
}

func writeNew(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	return err
}
