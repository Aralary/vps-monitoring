// Package domain describes local server identities and sanitized client results.
package domain

import (
	"crypto/x509"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Aralary/vps-monitoring/internal/protocol"
)

// Server is input only. Never include a URL or token in user-visible errors.
type Server struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	URL   string `json:"url"`
	Token string `json:"token"`
	// Certificate is the private profile's only trusted leaf, or nil for system trust.
	Certificate *x509.Certificate `json:"-"`
	// LocalForwardPort changes the TCP destination only. Zero means direct HTTPS.
	LocalForwardPort uint16 `json:"-"`
}

var serverID = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)

func ValidID(id string) bool { return serverID.MatchString(id) }
func Label(name string, maxLength int) bool {
	return name != "" && strings.TrimSpace(name) == name && utf8.RuneCountInString(name) <= maxLength &&
		strings.IndexFunc(name, func(r rune) bool { return !unicode.IsPrint(r) || r == utf8.RuneError }) < 0
}

type Status string

const (
	OK          Status = "ok"
	Offline     Status = "offline"
	Auth        Status = "auth"
	Forbidden   Status = "forbidden"
	TLS         Status = "tls"
	Stale       Status = "stale"
	Invalid     Status = "invalid"
	Unavailable Status = "unavailable"
)

// Result deliberately has no connection settings. The private payload is emitted
// only in the dedicated single-server output channel.
type Result struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	Status  Status            `json:"status"`
	Metrics *protocol.Metrics `json:"metrics"`
	Online  *protocol.Online  `json:"online,omitempty"`
}

func (s Server) Result(status Status) Result { return Result{ID: s.ID, Name: s.Name, Status: status} }
