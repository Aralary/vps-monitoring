// Command pack encrypts an Android profile from stdin for offline transfer.
package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"unicode/utf8"
)

const (
	header  = "VPSMON1"
	maxSize = 256 << 10
)

func main() {
	if err := run(os.Args[1:], os.Stdin); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, input io.Reader) error {
	flags := flag.NewFlagSet("pack", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	out := flags.String("out", "", "encrypted profile")
	code := flags.String("code", "", "transfer code")
	if flags.Parse(args) != nil || flags.NArg() != 0 || *out == "" || *code == "" || *out == *code {
		return errors.New("usage: pack -out PROFILE -code CODE < profile.json")
	}
	data, err := io.ReadAll(io.LimitReader(input, maxSize+1))
	if err != nil || len(data) > maxSize || !validProfile(data) {
		return errors.New("invalid Android profile or input larger than 256 KiB")
	}

	var key [16]byte
	rand.Read(key[:])
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return errors.New("cannot initialize AES")
	}
	gcm, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return errors.New("cannot initialize GCM")
	}
	// Seal prepends its 12-byte nonce and appends the 16-byte tag.
	sealed := gcm.Seal([]byte(header), nil, data, []byte(header))
	var text bytes.Buffer
	for i := 0; i < len(key); i += 2 {
		if i > 0 {
			text.WriteByte('-')
		}
		fmt.Fprintf(&text, "%x", key[i:i+2])
	}
	text.WriteByte('\n')
	if !writeNew(*out, sealed) {
		return errors.New("cannot create new profile file")
	}
	if !writeNew(*code, text.Bytes()) {
		os.Remove(*out)
		return errors.New("cannot create new code file")
	}
	return nil
}

// Android performs full connection and dictionary validation on import.
func validProfile(data []byte) bool {
	var profile struct {
		Servers []struct {
			Name        string `json:"name"`
			URL         string `json:"url"`
			Token       string `json:"token"`
			Certificate string `json:"certificate_der"`
			Names       string `json:"local_xray_names"`
		} `json:"servers"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if !utf8.Valid(data) || !json.Valid(data) || decoder.Decode(&profile) != nil || len(profile.Servers) == 0 || len(profile.Servers) > 16 {
		return false
	}
	for _, s := range profile.Servers {
		if s.Name == "" || s.URL == "" || s.Token == "" {
			return false
		}
	}
	return true
}

func writeNew(path string, data []byte) bool {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return false
	}
	_, err = file.Write(data)
	if closeErr := file.Close(); err != nil || closeErr != nil {
		os.Remove(path)
		return false
	}
	return true
}
