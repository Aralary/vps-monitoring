package main

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

const sample = `{"servers":[{"name":"Тест","url":"https://example.invalid","token":"example","local_xray_names":"Клён = example@example.invalid"}]}`

func TestRoundTrip(t *testing.T) {
	dir := t.TempDir()
	out, code := filepath.Join(dir, "profile"), filepath.Join(dir, "code")
	if err := run([]string{"-out", out, "-code", code}, strings.NewReader(sample)); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		for _, path := range []string{out, code} {
			info, err := os.Stat(path)
			if err != nil || info.Mode().Perm() != 0600 {
				t.Fatal("expected private file")
			}
		}
	}
	text, err := os.ReadFile(code)
	if err != nil || !regexp.MustCompile(`^[a-f0-9]{4}(-[a-f0-9]{4}){7}\n$`).Match(text) {
		t.Fatal("invalid code format")
	}
	key, err := hex.DecodeString(strings.ReplaceAll(strings.TrimSpace(string(text)), "-", ""))
	if err != nil {
		t.Fatal("cannot read key")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil || len(data) != 7+12+len(sample)+16 || string(data[:7]) != "VPSMON1" {
		t.Fatal("invalid encrypted file format")
	}
	plain, err := gcm.Open(nil, data[7:19], data[19:], data[:7])
	if err != nil || string(plain) != sample {
		t.Fatal("profile did not round-trip")
	}
}

func TestExistingFilesPreserved(t *testing.T) {
	for _, existing := range []string{"profile", "code"} {
		t.Run(existing, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, existing)
			if err := os.WriteFile(path, []byte("keep"), 0600); err != nil {
				t.Fatal(err)
			}
			args := []string{"-out", filepath.Join(dir, "profile"), "-code", filepath.Join(dir, "code")}
			if run(args, strings.NewReader(sample)) == nil {
				t.Fatal("expected existing file error")
			}
			got, err := os.ReadFile(path)
			if err != nil || string(got) != "keep" {
				t.Fatal("existing file changed")
			}
			files, err := os.ReadDir(dir)
			if err != nil || len(files) != 1 {
				t.Fatal("partial output left behind")
			}
		})
	}
}

func TestInvalidInput(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "profile")
	args := []string{"-out", out, "-code", filepath.Join(dir, "code")}
	for _, input := range []string{sample + "{}", `{"servers":[]}`, strings.Replace(sample, "{", `{"demo":true,`, 1),
		sample + strings.Repeat(" ", maxSize+1-len(sample))} {
		if run(args, strings.NewReader(input)) == nil {
			t.Fatal("accepted invalid profile")
		}
	}
	if _, err := os.Stat(out); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unexpected output")
	}
}
