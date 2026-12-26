// Package config parses private settings without including input in diagnostics.
package config

import (
	"bytes"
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

func Parse(r io.Reader) ([]domain.Server, error) {
	var file struct {
		Servers []domain.Server `json:"servers"`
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
	for i, s := range file.Servers {
		if !domain.ValidID(s.ID) || !domain.Label(s.Name, 48) || ids[s.ID] || secrets[s.Token] || !protocol.ValidToken(s.Token) || !validURL(s.URL) {
			return nil, ErrConfig
		}
		ids[s.ID], secrets[s.Token] = true, true
		file.Servers[i].URL = strings.TrimSuffix(s.URL, "/")
	}
	return file.Servers, nil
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
