// Package config parses private settings without including input in diagnostics.
package config

import (
	"bytes"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"strconv"
	"strings"

	"github.com/Aralary/vps-monitoring/internal/client/domain"
	"github.com/Aralary/vps-monitoring/internal/protocol"
	"github.com/Aralary/vps-monitoring/internal/strictjson"
)

const MaxSize = 64 << 10

var ErrConfig = errors.New("проверьте приватный файл серверов")

type profile struct {
	domain.Server
	// Distinguish an omitted field from null and an empty string.
	CertificateDER json.RawMessage `json:"certificate_der"`
	ForwardPort    json.RawMessage `json:"local_forward_port"`
}

func Parse(r io.Reader) ([]domain.Server, error) {
	var file struct {
		Servers []profile `json:"servers"`
	}
	data, err := io.ReadAll(io.LimitReader(r, MaxSize+1))
	if err != nil || len(data) > MaxSize || !strictjson.UniqueFields(data, "") {
		return nil, ErrConfig
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(&file) != nil || d.Decode(new(any)) != io.EOF || len(file.Servers) == 0 || len(file.Servers) > 16 {
		return nil, ErrConfig
	}
	ids, secrets := make(map[string]bool), make(map[string]bool)
	servers := make([]domain.Server, len(file.Servers))
	for i, s := range file.Servers {
		if !domain.ValidID(s.ID) || !domain.Label(s.Name, 48) || ids[s.ID] || secrets[s.Token] || !protocol.ValidToken(s.Token) || !validURL(s.URL) {
			return nil, ErrConfig
		}
		ids[s.ID], secrets[s.Token] = true, true
		if s.CertificateDER != nil {
			var encoded string
			if json.Unmarshal(s.CertificateDER, &encoded) != nil || encoded == "" {
				return nil, ErrConfig
			}
			der, err := base64.StdEncoding.DecodeString(encoded)
			if err != nil || base64.StdEncoding.EncodeToString(der) != encoded {
				return nil, ErrConfig
			}
			leaf, err := x509.ParseCertificate(der)
			if err != nil || leaf.IsCA {
				return nil, ErrConfig
			}
			s.Certificate = leaf
		}
		if s.ForwardPort != nil {
			if s.Certificate == nil || json.Unmarshal(s.ForwardPort, &s.LocalForwardPort) != nil || s.LocalForwardPort == 0 {
				return nil, ErrConfig
			}
		}
		s.URL = strings.TrimSuffix(s.URL, "/")
		servers[i] = s.Server
	}
	return servers, nil
}

func validURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Opaque != "" ||
		strings.ContainsAny(raw, "?#%\\") || strings.HasSuffix(u.Host, ":") || u.Path != "" && u.Path != "/" {
		return false
	}
	if port := u.Port(); port != "" {
		p, err := strconv.ParseUint(port, 10, 16)
		if err != nil || p == 0 {
			return false
		}
	}
	return true
}
